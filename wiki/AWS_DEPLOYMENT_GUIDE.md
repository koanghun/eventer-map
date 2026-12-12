# ☁️ AWS 서버리스 & 정적 배포 가이드 (AWS Deployment Guide)

[⬅️ 홈으로 돌아가기](./Home.md) | [관련 문서: 시스템 아키텍처](./ARCHITECTURE.md) | [기술 스택](./TECH_STACK.md)

이 문서는 Eventer Map의 **프론트엔드(S3 + CloudFront OAC)**, **백엔드(AWS Lambda + API Gateway)**, **데이터베이스(NAS Docker PostgreSQL)** 하이브리드 서버리스 배포 아키텍처와 원클릭 배포/CI·CD 운영 방법을 설명합니다.

---

## 1. 🗺️ 배포 인프라 아키텍처

```mermaid
flowchart LR
    User(["사용자 브라우저"])

    subgraph AWS_Cloud["AWS 클라우드 (단일 SAM Stack: eventer-map-stack)"]
        direction TB
        CF["Amazon CloudFront<br/>(HTTPS / HTTP3 / SPA 라우팅)"]
        S3[("Amazon S3 Bucket<br/>(React 정적 빌드본 · 비공개)")]
        APIGW["Amazon API Gateway<br/>(HTTP API)"]
        Lambda["AWS Lambda<br/>(Go arm64 · provided.al2023)"]
        DDB[("Amazon DynamoDB<br/>(OAuthStatesTable · TTL)")]
        ShareLambda["AWS Lambda · Function URL<br/>(SharePreviewFunction · 공유 미리보기)"]

        CF -->|"OAC (SigV4 서명)<br/>정적 파일 조회"| S3
        CF -->|"/e/* · OAC (SigV4 서명)<br/>이벤트별 OG/X Card HTML"| ShareLambda
        APIGW -->|"$default 라우트"| Lambda
        Lambda <-->|"PKCE state 저장/원자 소비"| DDB
    end

    subgraph NAS_Env["온프레미스 (Synology NAS - Docker)"]
        PG[("PostgreSQL 18 + WAL-G<br/>(eventer-postgres · hostssl 전용)")]
    end

    subgraph Backup_Stack["AWS 백업 스택 (eventer-map-db-backup · 별도 Stack · CI/CD 대상 아님)"]
        DumpBucket[("S3 덤프 버킷<br/>(age 암호화 · Object Lock)")]
        WalBucket[("S3 WAL 버킷<br/>(libsodium 암호화 · 버전 관리)")]
    end

    User -->|"정적 웹 접속 (HTTPS)"| CF
    User -->|"API 호출 (CORS + Credentials)"| APIGW
    Lambda -->|"TLS 암호화 연결<br/>(제한된 sql.DB 커넥션 풀)"| PG
    ShareLambda -->|"이벤트 읽기 전용"| PG
    PG -.->|"WAL 연속 아카이빙 · 주간 베이스 백업"| WalBucket
    PG -.->|"일일 덤프 (pg-backup.sh)"| DumpBucket
```

---

## 2. 🔧 1단계: 백엔드 서버리스 배포 대응 설계 (`backend/`)

### 2.1. Lambda ➔ NAS DB 커넥션 풀 제한 원리 (`cmd/server/main.go`)
상시 구동 서버(EC2 등)와 달리 **AWS Lambda는 동시 요청 수만큼 독립된 컨테이너(프로세스)가 각각 생성(Scale-out)**되며, 각 컨테이너는 요청이 끝난 뒤에도 수 분간 일시 정지(Freeze) 상태로 열린 TCP 커넥션을 유지합니다.

만약 Go `database/sql`의 기본값(`MaxOpenConns = 무제한`, `MaxIdleConns = 2`)을 그대로 사용하면 트래픽 급증 시 유휴/좀비 커넥션이 누적되어 NAS PostgreSQL(`max_connections=100`)이 고갈됩니다. 이를 방지하기 위해 `cmd/server/main.go`에 다음 4가지 제한을 적용합니다:

```go
db.SetMaxOpenConns(2)                  // 1) 단일 Lambda 컨테이너당 최대 활성 연결 수 제한
db.SetMaxIdleConns(1)                  // 2) Warm Start 재사용을 위해 유휴 연결은 딱 1개만 유지
db.SetConnMaxLifetime(5 * time.Minute) // 3) 공유기 NAT/방화벽 세션 타임아웃(broken pipe) 방지를 위해 5분마다 갱신
db.SetConnMaxIdleTime(1 * time.Minute) // 4) 1분 이상 놀고 있는 유휴 연결은 즉시 반환
```

| 설정 메서드 | 설정값 | 핵심 역할 및 기대 효과 |
| :--- | :--- | :--- |
| `SetMaxOpenConns` | `2` | Lambda 인스턴스 1개는 동시에 1개의 요청만 처리하므로 과도한 연결 생성을 원천 차단 |
| `SetMaxIdleConns` | `1` | 연속된 API 호출(Warm Start) 시 TCP/TLS 핸드셰이크 오버헤드를 제거하면서 유휴 연결을 절반으로 축소 |
| `SetConnMaxLifetime` | `5m` | AWS ➔ 외부 공유기(NAT) ➔ NAS 구간에서 유휴 TCP 세션이 방화벽에 의해 강제 종료되어 발생하는 `connection reset` 에러 방지 |
| `SetConnMaxIdleTime` | `1m` | 트래픽이 빠진 후 대기 중인 Lambda 컨테이너의 DB 연결을 신속히 회수 |

### 2.2. 프로덕션 쿠키(`refreshToken`) 보안 및 도메인 분기 (`internal/handler/auth_handler.go`)
- `buildRefreshTokenCookie()` 헬퍼를 통해 로컬(`ENV=local`)과 배포 환경(`ENV=prod`)의 쿠키 정책을 자동 분기합니다.
  - **`Secure` 플래그**: `ENV != "local"`일 때 자동으로 `Secure: true`가 적용되어 HTTPS 통신에서만 쿠키가 전송됩니다.
  - **`SameSite` 모드 (`COOKIE_SAMESITE`)**:
    - 프론트엔드는 API를 같은 오리진의 `/api/*`로 호출하고, CloudFront가 이를 API Gateway로 프록시합니다(`ApiPathRewriteFunction`이 `/api` 접두사 제거). 따라서 `refreshToken`은 퍼스트파티 쿠키가 되어 기본값 `COOKIE_SAMESITE=Lax`로 충분합니다.
    - `*.execute-api...` 주소를 프론트에서 직접 호출하면 쿠키가 서드파티로 취급되어 Safari/Brave/Chrome 시크릿 모드 등에서 차단되고, 새로고침 시 로그아웃됩니다. 이 방식은 쓰지 마세요.
    - SPA 라우팅은 `SpaRoutingFunction`(확장자 없는 경로 → `/index.html`)이 처리합니다. 배포 전역 `CustomErrorResponses`는 API의 403/404까지 `index.html`로 바꾸므로 사용하지 않습니다.

### 2.3. JWT 서명 시크릿 환경변수 분리 (`internal/service/auth_service.go`)
- `GetJWTSecret()` 함수가 `JWT_SECRET` 환경변수를 우선 로드하며, 설정되지 않은 로컬 개발 환경(`ENV`가 비었거나 `local`이고 Lambda가 아님)에서만 개발용 기본 키로 폴백합니다. 그 밖의 환경에서 `JWT_SECRET`이 없으면 API 서버가 기동을 거부합니다(`CheckJWTSecret`).
- CORS는 `CORS_ORIGINS`에 있는 Origin만 쿠키 포함으로 허용합니다. `http://localhost:*`·`http://127.0.0.1:*` 자동 허용은 로컬 개발 환경에서만 적용되므로, 로컬 프론트엔드를 운영 API에 붙이려면 `CORS_ORIGINS`에 명시해야 합니다.

---

## 3. 🏗️ 2단계: AWS SAM 통합 인프라 템플릿 (`backend/template.yaml`)

별도의 서드파티 IaC 도구 없이 **`backend/template.yaml` 단일 파일**로 백엔드와 프론트엔드 리소스를 한 번에 관리합니다 (기본 리전: `ap-northeast-1` Tokyo).

### 주요 프로비저닝 리소스
1. **`EventerMapApiFunction` (`AWS::Serverless::Function`)**:
   - **런타임/아키텍처**: `provided.al2023` + `arm64` (Graviton2 기반으로 x86 대비 가격 대비 성능 20% 이상 우수)
   - **빌드 방식**: `BuildMethod: makefile` (`GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -tags lambda.norpc -ldflags="-s -w"`)로 바이너리 크기를 최소화하여 콜드 스타트를 단축합니다.
   - **API Gateway (HTTP API)**: `$default` 라우트 하나로 모든 요청을 Lambda(페이로드 형식 2.0)에 전달합니다. 스로틀링은 `Globals.HttpApi.DefaultRouteSettings`(20 rps / burst 40)이며, CORS는 Go 미들웨어가 처리합니다. 이미지 업로드 등 바이너리 본문은 자동으로 base64 인코딩됩니다.
   - **자동 URL 연동**: `CORS_ORIGINS` 및 `X_REDIRECT_URI`가 비어 있더라도 생성된 `FrontendDistribution.DomainName` (`https://<cloudfront>`)을 자동으로 포함합니다. 커스텀 도메인(`HasCustomDomain`)이 설정되면 `CORS_ORIGINS`에 `https://<커스텀 도메인>`이 추가되고, `X_REDIRECT_URI` 기본값이 `https://<커스텀 도메인>/auth/x/callback`으로 바뀝니다(명시한 `XRedirectUri`가 항상 우선).
   - **최소 권한 IAM**: `MediaBucket` CRUD 권한(`S3CrudPolicy`)과 `OAuthStatesTable`에 대한 `dynamodb:PutItem`, `dynamodb:DeleteItem` 권한만 부여합니다.
2. **`MediaBucket` (`AWS::S3::Bucket`) + `MediaBucketPolicy`**:
   - 출연자 프로필 이미지·유저 프로필 사진 등 업로드 미디어 저장용 버킷이며, 모든 퍼블릭 액세스를 차단하고 `MediaBucketPolicy`로 CloudFront(OAC)의 `/artists/profiles/*`, `/users/profiles/*` 읽기(`s3:GetObject`)만 허용합니다. 이미지는 CloudFront의 같은 경로로 캐시되어 서빙되며(S3 직접 호출로 인한 무제한 전송 요금 차단), 새 업로드 URL은 `S3_PUBLIC_BASE_URL`(커스텀 도메인 또는 CloudFront 도메인, 템플릿이 자동 주입) 기준으로 저장됩니다. 커스텀 도메인 없이 스택을 처음 만드는 배포에서는 CloudFront 도메인을 아직 모르므로 이 값이 비어 업로드 URL이 비공개 S3 주소가 됩니다. 최초 배포 직후 `make deploy-be`를 한 번 더 실행한 뒤 이미지를 업로드하세요. 그 이전의 S3 직접 URL은 `000033`에서 같은 출처 경로(`/artists/profiles/<key>`)로 바뀌었습니다.
3. **`OAuthStatesTable` (`AWS::DynamoDB::Table`)**:
   - On-Demand(`PAY_PER_REQUEST`) 요금제, `state_hash` 파티션 키, `expires_at` TTL 자동 삭제 및 서버 측 암호화(`SSESpecification`)가 적용된 단기 OAuth PKCE/CSRF 상태 저장소입니다.
4. **`FrontendBucket` (`AWS::S3::Bucket`) + `FrontendBucketPolicy`**:
   - 모든 퍼블릭 액세스를 차단(`PublicAccessBlockConfiguration: true`)하고, 오직 CloudFront OAC를 통한 읽기(`s3:GetObject`)만 허용합니다.
5. **`FrontendOriginAccessControl` & `FrontendDistribution` (`AWS::CloudFront::Distribution`)**:
   - **HTTPS 강제 적용** (`ViewerProtocolPolicy: redirect-to-https`) 및 **HTTP/2 & HTTP/3** 활성화 (`PriceClass_200`)
   - **SPA 라우팅 지원 (`CustomErrorResponses`)**: React Router 경로(`/auth/x/callback` 등)로 직접 접속하거나 새로고침할 때 S3가 반환하는 `403`/`404` 응답을 `/index.html` (`200 OK`)로 변환하여 정상 렌더링합니다.
   - X Developer Portal Callback URI도 동일하게 `https://<프론트엔드 도메인>/auth/x/callback`으로 등록해야 합니다.
   - **커스텀 도메인 (`Aliases`, `ViewerCertificate`)**: `CustomDomainName`과 `AcmCertificateArn` 파라미터가 **둘 다** 있을 때만(`HasCustomDomain`) 도메인을 연결하고 ACM 인증서(`sni-only`, `TLSv1.2_2021`)를 적용합니다. 하나라도 비어 있으면 기존처럼 `*.cloudfront.net` 기본 인증서로 동작합니다. 설정 절차는 [4.4](#44-프론트엔드-커스텀-도메인-연결-eventermapcom)를 참고하세요.
   - **공유 링크 경로 (`CacheBehaviors: /e/*`)**: `GET`/`HEAD`만 허용하며 `SharePreviewOrigin`(아래 6번)으로 보냅니다. 캐시 정책은 Managed-CachingOptimized이며 Lambda가 내려주는 `Cache-Control: public, max-age=300`(5분)을 따릅니다.
6. **`SharePreviewFunction` (`AWS::Serverless::Function`) + `SharePreviewOriginAccessControl` + `SharePreviewUrlPermission` / `SharePreviewInvokePermission`**:
   - **역할**: 공유 링크 `https://<프론트엔드 도메인>/e/{eventId}`에 대해 이벤트별 Open Graph / X Card 메타 태그가 담긴 HTML을 반환하고, 브라우저는 `meta refresh`로 SPA 딥링크(`/?eventId=…&start=…&end=…`)로 이동합니다. X 등 SNS 크롤러는 JavaScript를 실행하지 않으므로, 정적 `index.html`(SPA)만으로는 이벤트별 미리보기 카드를 만들 수 없어 서버 측 렌더링이 필요합니다.
   - **구성**: `EventerMapApiFunction`과 **같은 바이너리**(`CodeUri: .build`)를 `SERVER_MODE=share-preview`로 실행합니다. 이 모드는 `/e/{eventId}` 라우트만 등록하며 API·인증·CORS 미들웨어와 S3/X/SMTP 초기화를 건너뜁니다. 환경변수는 `ENV`, `SERVER_MODE`, `DATABASE_URL`만 받고, `MemorySize: 128`, `Timeout: 10`입니다.
   - **접근 제어**: `FunctionUrlConfig.AuthType: AWS_IAM` + Lambda용 OAC(`OriginAccessControlOriginType: lambda`)로 CloudFront 서명 요청만 허용합니다. `cloudfront.amazonaws.com`에 해당 배포(`SourceArn`) 한정으로 `lambda:InvokeFunctionUrl`과 `lambda:InvokeFunction` 두 권한을 모두 부여합니다.
   - **별도 함수로 분리한 이유 (CloudFormation 순환 참조 회피)**: `EventerMapApiFunction`은 환경변수(`CORS_ORIGINS`, `X_REDIRECT_URI`)에서 `FrontendDistribution.DomainName`을 참조합니다. 여기서 CloudFront가 `/e/*`를 기존 API Gateway로 보내도록 하면 `API Lambda → CloudFront → API Gateway → API Lambda` 의존 고리가 생겨 스택을 만들 수 없습니다. `SharePreviewFunction`은 CloudFront를 참조하지 않으므로 `SharePreviewFunction → CloudFront → API Lambda` 단방향으로 생성됩니다.
   - **장애 시 동작**: 권한 오류 등으로 Lambda 오리진이 `403`을 반환하면 배포 전역 `CustomErrorResponses`가 `index.html`을 반환하고, 프론트엔드의 `/e/:eventId` 라우트(`SharedEventRedirectPage.tsx`)가 `/?eventId=…`로 넘겨 줍니다. 링크는 계속 열리지만 미리보기 카드는 기본 `Eventer Map`으로 표시됩니다.
   - **배포 후 확인**: `curl -s https://<프론트엔드 도메인>/e/<이벤트ID>` 응답에 `og:title`이 있으면 정상이고, `<div id="root">`가 보이면 위 Lambda 호출 권한을 점검합니다.

---

## 4. 🚀 3단계: 원클릭 배포 스크립트 및 GitHub Actions CI/CD

### 4.1. 로컬 원클릭 배포 (`Makefile`)
루트 [`Makefile`](../Makefile)은 CloudFormation Stack Output(`EventerMapApi`, `FrontendBucketName`, `CloudFrontDistributionId`)을 자동으로 조회하여 수동 복사/붙여넣기 없이 배포합니다. (`backend/Makefile`의 `make deploy`는 SAM CLI가 없으면 AWS CLI `cloudformation package + deploy`로 자동 폴백합니다.)

#### 로컬 DB vs AWS 배포 DB 분리 (`PROD_DATABASE_URL`)
- `backend/.env`에서 로컬 개발용 내부망 DB(`DATABASE_URL`, 예: `<내부망 IP>:<DB 포트>`)와 AWS Lambda 배포용 공인/DDNS DB(`PROD_DATABASE_URL`, 예: `<NAS DDNS 호스트>:<DB 포트>`)를 분리하여 관리할 수 있습니다.
- `make deploy-be` 실행 시 `PROD_DATABASE_URL`이 설정되어 있으면 우선 사용하며, 사설/루프백 IP가 Lambda에 잘못 주입되지 않도록 사전 차단합니다.

#### 프론트엔드 차등 캐싱 전략 (`make deploy-fe`)
- `frontend/.env`에서 Google Maps / OAuth 키를 로드하되, `REACT_APP_API_URL`은 CloudFormation Stack Output(`EventerMapApi`)으로 자동 덮어써서 로컬 주소(`http://localhost:8080`)가 프로덕션 빌드에 섞이지 않도록 보장합니다.
- **해시된 정적 에셋 (`build/static/*`)**: 파일명에 콘텐츠 해시가 포함되므로 `Cache-Control: public, max-age=31536000, immutable` 헤더를 부여해 브라우저와 CloudFront에 **1년간 영구 캐싱**합니다.
- **엔트리 파일 (`index.html`, `asset-manifest.json`)**: 배포 즉시 새 버전을 가리켜야 하므로 `Cache-Control: no-cache, no-store, must-revalidate`를 부여하고, CloudFront 무효화(Invalidation)도 `/index.html`과 `/` 경로만 최소 실행하여 비용과 반영 시간을 절약합니다.

#### 명령어 요약
```bash
# 0. AWS CLI 미설치 시 사용자 영역(~/.local/bin)에 설치 후 자격 증명 등록
make install-aws-cli
aws configure

# 1. 배포 전 CLI, 자격 증명, backend/.env, frontend/.env 사전 점검
make deploy-check

# 2. 로컬 CI 검증 (OpenAPI/sqlc/Orval 코드 생성 정합성 + 백엔드/프론트엔드 테스트·빌드)
make verify-codegen
make ci

# 3. (선택) GitHub Actions OIDC IAM Role 생성 및 GitHub Secrets 일괄 동기화
make setup-oidc
make setup-github-secrets

# 4. 최초 1회: backend/.env에 배포 환경변수 설정 후 백엔드 & 인프라 생성
make deploy-be

# 5. 생성된 CloudFront URL 및 API Gateway 엔드포인트 확인
make stack-outputs

# 6. 프론트엔드 빌드 + S3 동기화 + CloudFront 캐시 무효화
make deploy-fe

# 7. 이후 백엔드 + 프론트엔드 통합 배포 시
make deploy-all
```

### 4.2. GitHub Actions CI/CD 파이프라인 (`.github/workflows/ci.yml`, `.github/workflows/deploy.yml`)

#### 1) CI 검증 파이프라인 (`.github/workflows/ci.yml`)
`main`, `release`, `develop`, `aws-dev` 브랜치로의 Push 및 Pull Request(또는 `workflow_dispatch`)마다 다음 2개의 Job이 병렬로 실행됩니다:
1. **`backend-ci`**:
   - `oapi-codegen@v2.8.2` 및 `sqlc@v1.31.1`을 설치한 뒤 `make generate`를 실행하고 `git diff --exit-code`로 OpenAPI/SQL 자동 생성 코드의 정합성을 검증합니다.
   - `go vet ./...`, `go test -v -race ./...`, AWS Lambda `linux/arm64` 바이너리 빌드(`make build`)를 검증합니다.
2. **`frontend-ci`**:
   - `npm ci` 후 `npm run generate:api`를 실행하고 `git diff --exit-code src/api/generated/`로 Orval 생성 코드 정합성을 검증합니다.
   - `npx tsc --noEmit`, `CI=true npm test -- --watchAll=false`, `CI=true npm run build`를 검증합니다.

#### 2) CD 자동 배포 파이프라인 (`.github/workflows/deploy.yml`)
[`backend/github-oidc.yaml`](../backend/github-oidc.yaml)(`make setup-oidc`)로 OIDC 연동을 완료하고 `make setup-github-secrets`(또는 GitHub Web UI)로 Secrets를 등록한 뒤, `main` 또는 `release` 브랜치에 푸시하거나 `workflow_dispatch`(`stage`: `prod`/`dev`)로 수동 실행하면 아래 순서대로 실행됩니다:
1. **`verify-backend` & `verify-frontend` (사전 품질 게이트)**:
   - 코드 생성 정합성, 타입체크, 단위 테스트, 빌드 검증을 모두 통과해야만 실제 AWS 배포 Job이 시작됩니다.
2. **`deploy-backend`**:
   - 필수 GitHub Secrets(`AWS_ROLE_ARN`, `DATABASE_URL`/`PROD_DATABASE_URL`, `JWT_SECRET`, `ORIGIN_VERIFY_SECRET`) 존재 여부를 먼저 확인합니다.
   - AWS IAM OIDC(`aws-actions/configure-aws-credentials@v6`)와 `aws-actions/setup-sam@v3`로 임시 권한·도구를 구성하고 `make deploy`를 실행하여 Lambda 및 인프라를 갱신합니다. 이때 `backend/Makefile`은 값이 있는 선택 파라미터만 `--parameter-overrides`로 동적 전달해 빈 값 포맷 오류를 방지합니다(`template.yaml`의 `Default: ""` 폴백).
   - CloudFormation Stack Output에서 `api_url`, `s3_bucket`, `cf_dist_id`, `frontend_url`, `media_bucket`을 추출해 다음 Job으로 전달합니다.
3. **`deploy-frontend`**:
   - 필수 GitHub Secrets(`REACT_APP_GOOGLE_MAPS_API_KEY`, `REACT_APP_GOOGLE_CLIENT_ID`) 존재 여부를 확인한 뒤, 전달받은 `api_url`을 `REACT_APP_API_URL`에 자동 주입하여 `CI=true npm run build`를 수행합니다.
   - S3 차등 캐싱 업로드 및 CloudFront 캐시 무효화를 완료한 뒤, `$GITHUB_STEP_SUMMARY`에 배포 URL 요약표를 출력합니다.

#### 배포 환경변수 / GitHub Secrets & Variables 목록
| 구분 | 이름 | 설명 | 비고 |
| :--- | :--- | :--- | :--- |
| **Secrets** | `AWS_ROLE_ARN` | GitHub OIDC 연동용 AWS IAM Role ARN (`make setup-oidc` 출력값) | 필수 |
| **Secrets** | `DATABASE_URL` | 외부 접속 가능한 PostgreSQL URL (`?sslmode=require&connect_timeout=5` 권장) | 필수 (로컬에서는 `PROD_DATABASE_URL` 우선) |
| **Secrets** | `PROD_DATABASE_URL` | Lambda 배포 전용 DB URL (설정 시 `DATABASE_URL`보다 우선) | 선택 |
| **Secrets** | `JWT_SECRET` | 프로덕션 JWT 서명 시크릿 키 | 필수 |
| **Secrets** | `ORIGIN_VERIFY_SECRET` | CloudFront가 `/api/*` 오리진 요청에 붙이는 `X-Origin-Verify` 공유 비밀(32자 이상, `openssl rand -hex 32`). 이 헤더가 없는 요청(execute-api URL 직접 호출)은 API가 403으로 거부 | 필수 |
| **Secrets** | `CORS_ORIGINS` | 추가 허용 프론트엔드 Origin. CloudFront URL과 커스텀 도메인은 자동 추가되며, 여기에 넣어도 `make deploy`가 중복을 제거함 | 선택 |
| **Secrets** | `COOKIE_DOMAIN` | 커스텀 도메인 공유 시 예: `.eventermap.com` | 선택 |
| **Secrets** | `COOKIE_SAMESITE` | 기본값 `Lax` (CloudFront `/api` 동일 오리진 프록시 사용) | 선택 |
| **Secrets** | `X_CLIENT_ID` | X Developer Portal OAuth 2.0 Client ID | X 로그인 사용 시 |
| **Secrets** | `X_CLIENT_SECRET` | X Developer Portal OAuth 2.0 Client Secret (백엔드 전용) | X 로그인 사용 시 |
| **Secrets** | `X_REDIRECT_URI` | X OAuth 2.0 Callback URL (비워두면 `https://<커스텀 도메인 또는 cloudfront>/auth/x/callback` 자동 설정) | 선택 |
| **Vars** | `CUSTOM_DOMAIN_NAME` | CloudFront에 연결할 프론트엔드 커스텀 도메인 (예: `eventermap.com`) | 선택 (`ACM_CERTIFICATE_ARN`과 함께) |
| **Vars** | `ACM_CERTIFICATE_ARN` | `CUSTOM_DOMAIN_NAME`을 포함하는 **us-east-1** ACM 인증서 ARN | 선택 (`CUSTOM_DOMAIN_NAME`과 함께) |
| **Vars / Secrets** | `X_REQUEST_EMAIL` | `true` 설정 시 `users.email` 스코프 요청 (기본값 `false`) | 선택 |
| **Secrets** | `SMTP_HOST` | SMTP 메일 서버 호스트 (비워두면 CloudWatch Logs MockMailer 동작) | 이메일 인증 사용 시 |
| **Vars / Secrets** | `SMTP_PORT` | SMTP 포트 (기본값 `587`, SSL 사용 시 `465`) | 선택 |
| **Secrets** | `SMTP_USER` | SMTP 로그인 아이디 | 이메일 인증 사용 시 |
| **Secrets** | `SMTP_PASSWORD` | SMTP 로그인 비밀번호 / 앱 비밀번호 | 이메일 인증 사용 시 |
| **Secrets** | `SMTP_FROM` | 발신자 이메일 주소 (비워두면 `SMTP_USER` 사용) | 선택 |
| **Secrets** | `REACT_APP_GOOGLE_MAPS_API_KEY` | 프론트엔드 Google Maps JavaScript API 키 | 필수 |
| **Secrets** | `REACT_APP_GOOGLE_CLIENT_ID` | 프론트엔드 Google OAuth Client ID | 필수 |

### 4.3. X Developer Portal & 로컬 개발 환경 설정 팁
- **X Developer Portal 설정**:
  - **Type of App**: `Web App, Automated App or Bot` (**Confidential client**)
  - **Callback URI / Redirect URL**: 프로덕션은 `https://<CloudFront 또는 커스텀 도메인>/auth/x/callback`, 로컬은 `http://localhost:3000/auth/x/callback`
  - **Request email from users** 옵션: 기본 `X_REQUEST_EMAIL=false`일 때는 꺼두어도 정상 가입·연동되며, `true`로 사용할 경우 Portal에서도 이메일 권한 및 이용약관/개인정보처리방침 URL을 활성화해야 합니다.
- **로컬 개발(`ENV=local`) 환경변수**:
  - `DYNAMODB_OAUTH_STATE_TABLE`을 비워두면 자동으로 단일 프로세스 `InMemoryOAuthStateStore`로 동작합니다. 로컬 DynamoDB(LocalStack/DynamoDB Local)를 연동하려면 `DYNAMODB_OAUTH_STATE_TABLE`과 `DYNAMODB_ENDPOINT_URL`을 함께 설정합니다.
  - 비-로컬(`ENV != local` 또는 Lambda) 환경에서 `DYNAMODB_OAUTH_STATE_TABLE`이 누락되면 fail-closed로 X OAuth 요청을 거부(`503 X_OAUTH_NOT_CONFIGURED`)합니다.

### 4.4. 프론트엔드 커스텀 도메인 연결 (`eventermap.com`)
CloudFront는 기본적으로 `*.cloudfront.net` 주소만 가지므로, 공유 링크와 X 미리보기 카드에 이 주소가 그대로 표시됩니다. 커스텀 도메인을 연결하려면 다음 순서로 진행합니다.

1. **ACM 인증서 발급 (반드시 `us-east-1`)**: AWS Certificate Manager에서 `eventermap.com`(필요하면 `www.eventermap.com` 추가) 인증서를 요청하고, 안내되는 CNAME 레코드를 도메인 DNS에 추가해 DNS 검증을 완료합니다. CloudFront는 `us-east-1` 인증서만 사용할 수 있습니다.
2. **GitHub Variables 등록**: `CUSTOM_DOMAIN_NAME=eventermap.com`, `ACM_CERTIFICATE_ARN=arn:aws:acm:us-east-1:...`를 저장소 Variables에 등록합니다. 로컬 `make deploy`에서는 같은 이름의 환경변수(`backend/.env`)를 사용합니다.
3. **배포**: `make deploy` 또는 GitHub Actions 배포를 실행하면 CloudFront에 `Aliases`와 인증서가 적용됩니다. 배포 전에 같은 도메인이 다른 CloudFront 배포에 연결되어 있지 않아야 합니다.
4. **DNS 레코드**: Stack Output `CloudFrontDomainName`(`dxxxx.cloudfront.net`)을 대상으로 도메인 DNS에 레코드를 추가합니다. 루트 도메인(`eventermap.com`)은 일반 CNAME을 쓸 수 없으므로 Route 53 ALIAS 또는 DNS 업체의 ALIAS/ANAME/CNAME flattening을 사용합니다.
5. **연동 설정 갱신**:
   - X Developer Portal Callback URI에 `https://eventermap.com/auth/x/callback`을 추가합니다. GitHub Secret `X_REDIRECT_URI`를 명시해 두었다면 같은 값으로 바꾸거나 비워 두어 자동 설정을 사용합니다.
   - `CORS_ORIGINS`에는 커스텀 도메인이 자동 추가되므로 별도 등록이 필요 없습니다.
   - 프론트엔드 빌드 시 `REACT_APP_SITE_URL`에 Stack Output `FrontendUrl`(커스텀 도메인)이 자동으로 들어가므로, `*.cloudfront.net`으로 접속해도 공유 링크는 커스텀 도메인으로 만들어집니다. 커스텀 도메인을 붙인 뒤 프론트엔드를 한 번 다시 배포해야 반영됩니다.
   - API는 같은 도메인의 `/api/*`(CloudFront 프록시)로 호출되므로 별도 API 도메인이나 `COOKIE_DOMAIN` 설정이 필요 없습니다.
6. **확인**: `https://eventermap.com` 접속, X 로그인, `curl -s https://eventermap.com/e/<이벤트ID>`의 `og:title` 응답을 확인합니다. 기존 `*.cloudfront.net` 주소도 계속 동작합니다.

> **💡 DB 마이그레이션 보안 팁**: NAS의 PostgreSQL 포트를 GitHub Actions의 불특정 IP 대역에 개방하는 대신, 스키마 마이그레이션(`cd backend && make migrateup`)은 로컬 개발 PC 또는 NAS 내부망에서 실행하는 것을 권장합니다.

### 4.5. DB 백업·복구 운영 (NAS ➔ S3)

#### 현재 구성
| 구성 요소 | 위치 / 값 |
| :--- | :--- |
| 운영 DB 컨테이너 | `eventer-postgres` (이미지 `eventer-postgres:18-walg` = `postgres:18` + WAL-G v3.0.9, `restart: unless-stopped`) |
| compose 폴더 | NAS `/volume2/docker/eventer-postgres/` (`compose.yml`, `Dockerfile`, `walg.env`, `data/`) — 원본: `infra/nas/postgres/` |
| 데이터 | `/volume2/docker/eventer-postgres/data` ➔ 컨테이너 `/var/lib/postgresql` (실제 PGDATA `18/docker`) |
| 백업 스크립트 | NAS `/volume2/scripts/pg-backup.sh` + `pg-backup.env` (root 전용 600) + `bin/age` — 원본: `scripts/pg-backup.sh` |
| AWS CLI (NAS) | `/volume2/scripts/aws-cli` (v2 x86_64, 볼륨에 설치해 DSM 업데이트와 무관) — `pg-backup.env`의 `PATH=/volume2/scripts/aws-cli/bin:$PATH`로 사용 |
| AWS 스택 | `eventer-map-db-backup` (`backend/db-backup.yaml`, `make setup-db-backup`, CI/CD 대상 아님) |
| 덤프 버킷 | `eventer-map-db-backups-<계정>-ap-northeast-1` — Object Lock 30일(GOVERNANCE), 버전 관리 |
| WAL 버킷 | `eventer-map-db-wal-<계정>-ap-northeast-1` — 버전 관리, 35일 만료 (Object Lock 없음: WAL-G SDK가 체크섬 헤더 미지원) |
| NAS IAM 사용자 | `eventer-map-db-backup-writer` — 덤프 버킷 `PutObject`만, WAL 버킷 Put/Get/List만. **어느 버킷도 삭제 불가** |

> ℹ️ **NAS에는 AWS CLI를 직접 설치합니다**: `aws`가 PATH에 없으면 `pg-backup.sh`는 S3 호출마다 `amazon/aws-cli` 일회용 컨테이너(`pg-backup-aws-<작업>-…`)를 띄웁니다. 정상 종료(exit 0)여도 Container Manager가 "예기치 않게 중지" 알림을 보내 실제 `eventer-postgres` 장애 알림이 묻히므로, 이 알림을 끄지 말고 아래처럼 설치합니다(NAS, root).
> ```bash
> cd /volume2/scripts/tmp && curl -fsSLo awscli.zip https://awscli.amazonaws.com/awscli-exe-linux-x86_64-2.17.0.zip
> 7z x -y awscli.zip >/dev/null && ./aws/install -i /volume2/scripts/aws-cli -b /volume2/scripts/aws-cli/bin && rm -rf aws awscli.zip
> echo 'PATH=/volume2/scripts/aws-cli/bin:$PATH' >> /volume2/scripts/pg-backup.env
> ```
> 확인: `pg-backup.sh backup` 후 `docker events --since 10m --until "$(date -u +%FT%TZ)" --filter event=die`에 `pg-backup-aws-*`가 없어야 합니다. 업그레이드는 버전만 바꿔 `./aws/install ... --update`.

> ⚠️ **`postgres:latest` 금지**: 18부터 데이터 경로가 `/var/lib/postgresql/<메이저>/docker`라서, 메이저 버전이 바뀐 이미지로 재생성하면 기존 데이터 옆에 **빈 클러스터가 새로 기동**됩니다. 메이저 업그레이드는 `pg_upgrade`로 별도 진행합니다.

#### 아키텍처

```mermaid
flowchart LR
    subgraph NAS["Synology NAS (/volume2)"]
        subgraph PGC["eventer-postgres 컨테이너 (postgres:18 + WAL-G)"]
            PG[("PostgreSQL 18<br/>archive_mode=on")]
            WALG["wal-g"]
            PG -->|"archive_command<br/>(세그먼트 완료 또는 5분)"| WALG
        end
        Sched["DSM 작업 스케줄러 (root)"]
        Script["pg-backup.sh<br/>(pg_dump → 검증 → age 암호화)"]
        Sched -->|"매일 03:00"| Script
        Sched -->|"매주 일 04:00 · backup-push"| WALG
        Script -->|"docker exec pg_dump"| PG
    end

    Dev["개발 PC<br/>make migrateup"]

    subgraph S3["AWS S3 · eventer-map-db-backup 스택"]
        DumpB[("덤프 버킷<br/>daily/ · monthly/ · pre-migrate/<br/>Object Lock 30일")]
        WalB[("WAL 버킷<br/>wal_005/ · basebackups_005/<br/>버전 관리 · 35일")]
    end

    Script -->|"put-object + Content-MD5<br/>(NAS 사용자: Put만)"| DumpB
    WALG -->|"wal-push · backup-push<br/>(zstd + libsodium, 삭제 권한 없음)"| WalB
    Dev -->|"마이그레이션 직전 스냅샷"| DumpB

    Vault["비밀번호 관리자<br/>age 개인키 · WALG_LIBSODIUM_KEY"]
    Drill["복원 훈련 · 장애 복구<br/>(임시 컨테이너)"]
    DumpB -.-> Drill
    WalB -.-> Drill
    Vault -.->|"복원 시에만 사용"| Drill
```

**물리 백업과 논리 백업을 함께 두는 이유**: 한쪽이 망가져도 다른 쪽이 남도록 저장 방식·버킷·암호화 키를 모두 분리했습니다.

| | 물리 (WAL + 베이스 백업, WAL-G) | 논리 (덤프, pg-backup.sh) |
| :--- | :--- | :--- |
| 강점 | 임의 **시점** 복구, RPO ≤ 5분 | 파일 하나로 완결, **다른 메이저 버전**에도 복원 가능 |
| 약점 | WAL이 하나라도 빠지면 이후 복구 불가, 같은 메이저 버전만 | 덤프 시각으로만 복구 (최대 하루 손실) |
| 복호화 키 | `WALG_LIBSODIUM_KEY` | age 개인키 |

#### 워크플로우

**① 일일 덤프**
```mermaid
sequenceDiagram
    autonumber
    participant Sch as DSM 스케줄러
    participant B as pg-backup.sh
    participant P as eventer-postgres
    participant S3 as S3 덤프 버킷
    Sch->>B: backup (매일 03:00, root)
    B->>P: docker exec pg_dump -Fc
    P-->>B: 덤프 파일 (임시 폴더, 권한 600)
    B->>P: pg_restore --list (형식 검증)
    alt 검증 실패
        B-->>Sch: 비정상 종료 → DSM 이메일 (업로드 안 함)
    end
    B->>B: age 공개키로 암호화 후 평문 삭제
    B->>S3: put-object daily/… (Content-MD5)
    opt 매월 1일 (UTC)
        B->>S3: put-object monthly/…
    end
    Note over S3: Object Lock 30일 동안 삭제 불가<br/>이후 수명 주기 규칙으로 만료
```

**② WAL 연속 아카이빙 + 주간 베이스 백업**
```mermaid
sequenceDiagram
    autonumber
    participant App as Lambda (앱)
    participant P as PostgreSQL
    participant W as wal-g
    participant S3 as S3 WAL 버킷
    App->>P: INSERT / UPDATE (TLS)
    P->>P: WAL 기록 (pg_wal/)
    Note over P: 16MB 세그먼트가 차거나<br/>변경 후 5분 경과 (변경 없으면 업로드 없음)
    P->>W: archive_command: wal-push %p
    W->>S3: zstd 압축 + libsodium 암호화 업로드
    alt 성공
        W-->>P: exit 0 → 세그먼트 재사용 가능
    else 실패
        W-->>P: exit ≠ 0 → pg_wal에 보관하고 재시도 (failed_count 증가)
    end
    Note over P,S3: 매주 일 04:00 backup-push: 데이터 폴더 전체를 basebackups_005/에 업로드 (WAL 재생의 출발점)
```

**③ 시점 복구 (복원 훈련 drill-pitr · 실제 장애 공통)**
```mermaid
sequenceDiagram
    autonumber
    actor Op as 운영자
    participant N as 새 / 임시 컨테이너
    participant W as wal-g
    participant S3 as S3 WAL 버킷
    Op->>N: 빈 data 폴더 준비 (기존 데이터는 이동·보존)
    Op->>W: backup-fetch LATEST (또는 지정 백업)
    W->>S3: 베이스 백업 다운로드 · 복호화
    Op->>N: recovery.signal + restore_command (+ recovery_target_time)
    loop 대상 시점까지
        N->>W: wal-fetch %f %p
        W->>S3: WAL 세그먼트 다운로드
        N->>N: 변경 재생 (redo)
    end
    N->>N: promote (새 타임라인, 쓰기 가능)
    Op->>N: 행 수 · 마이그레이션 버전 확인 (drill은 운영 DB와 자동 비교)
    Note over N: 훈련 시 archive_mode=off · 포트 미공개 → 운영 WAL 접두사 오염 불가
```

**비용**: 변경이 없으면 WAL 업로드도 없고, 강제 전환된 세그먼트는 압축 후 수 KB입니다. 현재 규모에서 두 버킷 합계 월 $0.05 미만입니다(최악의 경우 5분마다 업로드 = 월 약 8,640 PUT ≈ $0.04). 예상치 못한 요금 감시는 AWS Budgets 월 $1 알림을 권장합니다.

#### 백업 종류와 보관
| 종류 | 생성 | 보관 | 복구 가능 시점 |
| :--- | :--- | :--- | :--- |
| `daily/` 덤프 (age 암호화) | DSM 스케줄러 매일 03:00 | 35일 | 덤프 시각 |
| `monthly/` 덤프 | 매월 1일(UTC) daily의 사본 | 400일 (30일 후 Glacier IR) | 덤프 시각 |
| `pre-migrate/` 덤프 | `make migrateup`/`migratedown` 직전 자동 | 90일 | 마이그레이션 직전 |
| WAL-G 베이스 백업 | DSM 스케줄러 매주 일 04:00 | 35일 | — |
| WAL 연속 아카이빙 | 상시 (`archive_timeout=300`) | 35일 | **최근 약 4주 내 임의 시점, RPO ≤ 5분** |

DSM 작업 스케줄러(사용자 root, 비정상 종료 시 이메일):
- 일일: `/volume2/scripts/pg-backup.sh backup`
- 주간: `docker exec -u postgres eventer-postgres wal-g backup-push /var/lib/postgresql/18/docker`

#### 비밀 보관 (분실 시 모든 백업 복호화 불가)
- **age 개인키** (`AGE-SECRET-KEY-...`), **`WALG_LIBSODIUM_KEY`**: 비밀번호 관리자 + 오프라인 사본. age 개인키는 **NAS·저장소에 두지 않습니다**(NAS에는 공개키만).
- NAS 액세스 키: `pg-backup.env`, `walg.env` 두 파일에만. 재발급: 새 키 발급 ➔ 두 파일 교체 ➔ 동작 확인 ➔ 옛 키 삭제(`aws iam delete-access-key`).

#### 상태 점검 (NAS, root)
```bash
docker exec -u postgres eventer-postgres psql -c "SELECT archived_count, failed_count, last_archived_time, last_failed_wal FROM pg_stat_archiver;"
docker exec -u postgres eventer-postgres wal-g backup-list
```
`failed_count`가 증가하면 즉시 `docker logs eventer-postgres`의 `wal-push` 오류를 확인합니다. 방치하면 `pg_wal`이 쌓여 디스크가 가득 찹니다(`/volume2` 사용률 96% 주의).

#### 월간 복원 훈련 (운영 DB에 쓰지 않음)
두 훈련 모두 포트 미공개 임시 컨테이너에서 수행하고 종료 시 자동 삭제되며, 복원본과 운영 DB의 행 수·마이그레이션 버전을 나란히 출력합니다. `DRILL OK`가 나와야 합격입니다.

**A. 덤프 복원 훈련** — 개인키를 비밀번호 관리자에서 꺼낼 수 있는지까지 검증합니다.
```bash
# 개발 PC: 최신 daily 덤프 다운로드 후 NAS로 전송
B=$(aws cloudformation describe-stacks --stack-name eventer-map-db-backup --region ap-northeast-1 \
  --query "Stacks[0].Outputs[?OutputKey=='BackupBucketName'].OutputValue" --output text)
K=$(aws s3 ls s3://$B/daily/ | sort | tail -1 | awk '{print $4}')
aws s3 cp s3://$B/daily/$K . && scp -O -P <SSH포트> $K <계정>@<NAS>:/volume2/scripts/tmp/

# NAS(root): 개인키는 메모리 파일시스템에 잠시만 둠
cat > /dev/shm/age.key        # 비밀번호 관리자의 키 3줄 붙여넣기 후 Ctrl+D
/volume2/scripts/pg-backup.sh drill --identity /dev/shm/age.key --file /volume2/scripts/tmp/<파일명>
shred -u /dev/shm/age.key /volume2/scripts/tmp/<파일명>
```

**B. 시점 복구(PITR) 훈련** — 최신 WAL을 밀어낸 뒤 베이스 백업 + WAL 재생으로 현재 시점까지 복구합니다.
```bash
/volume2/scripts/pg-backup.sh drill-pitr                                   # 최신 시점
/volume2/scripts/pg-backup.sh drill-pitr --target-time '2026-12-01 15:00:00+09'   # 특정 시점
```
`pg-backup.env`에 `WALG_ENV_FILE=/volume2/docker/eventer-postgres/walg.env`가 필요합니다. 재생할 WAL이 많으면 수십 분 걸릴 수 있습니다(`DRILL_RECOVERY_TIMEOUT`, 기본 3600초).

#### 실제 장애 시 복구
> NAS 자체(또는 자택 회선·전원)가 오래 복구되지 않으면 아래 대신 **[EC2 임시 DB 전환 절차서](./DB_DR_EC2_RUNBOOK.md)**를 따릅니다. 아래는 NAS가 살아 있을 때의 복구입니다.

**운영 컨테이너를 지우지 말고 먼저 `docker stop eventer-postgres`로 보존**한 뒤 진행합니다.

*시점 복구 (데이터 오삭제, 잘못된 마이그레이션 등)*
```bash
cd /volume2/docker/eventer-postgres
mv data data.broken-$(date +%Y%m%d%H%M)                 # 기존 데이터 보존
install -d -m 755 data data/18 && install -d -o 999 -g 999 -m 700 data/18/docker
docker run --rm --env-file walg.env -u postgres -v "$PWD/data:/var/lib/postgresql" \
  --entrypoint wal-g eventer-postgres:18-walg backup-fetch /var/lib/postgresql/18/docker LATEST
install -o 999 -g 999 -m 600 /dev/null data/18/docker/recovery.signal
# compose.yml의 command에 임시 추가 후 기동:
#   - -c
#   - restore_command=wal-g wal-fetch %f %p
#   - -c
#   - recovery_target_time=2026-12-01 12:34:00+09     # 생략하면 최신 시점까지
#   - -c
#   - recovery_target_action=promote
docker compose up -d && docker logs -f eventer-postgres   # "database system is ready to accept connections"
```
복구 확인 후 `compose.yml`에서 임시 옵션 3쌍을 제거하고 `docker compose up -d`로 재기동합니다. `recovery_target_time`은 해당 시점 **이전**의 베이스 백업이 있어야 하므로, 오래된 시점이면 `LATEST` 대신 `wal-g backup-list`에서 이름을 지정합니다.

*덤프로 복원 (WAL 손상 등 PITR 불가 시)* — 빈 새 클러스터를 만든 뒤:
```bash
PG_CONTAINER=eventer-postgres /volume2/scripts/pg-backup.sh restore \
  --identity /dev/shm/age.key --file <다운로드한 .dump.age> --target postgres
```
`restore`는 대상의 기존 객체를 DROP 후 재생성하며(단일 트랜잭션), 대화형으로 `restore` 입력을 요구합니다(비대화형은 `--yes` 필수).

#### 마이그레이션 전 스냅샷 (개발 PC)
`make migrateup`/`migratedown`은 먼저 `pre-migrate/` 스냅샷을 찍고, 성공해야만 마이그레이션을 실행합니다. 스냅샷은 마이그레이션과 같은 `DATABASE_URL`(`backend/.env`)을 덤프합니다.

개발 PC 1회 준비 (Ubuntu):
```bash
sudo apt install -y age postgresql-common
sudo /usr/share/postgresql-common/pgdg/apt.postgresql.org.sh -y   # PGDG 저장소 (기본 저장소는 16까지)
sudo apt install -y postgresql-client-18                            # 서버 메이저(18) 이상
```
개발 PC의 `scripts/pg-backup.env`(gitignored)는 **PC용**으로 둡니다: `PG_CONTAINER`·`AGE_BIN`·`BACKUP_WORK_DIR` 등 NAS 전용 값은 비우고(네이티브 `pg_dump`가 `DATABASE_URL`로 접속), `BACKUP_BUCKET`·`AGE_RECIPIENTS`·`AWS_REGION`은 NAS와 같은 값, S3 업로드 자격 증명은 NAS의 PutObject 전용 키 또는 PC의 AWS CLI 프로필을 씁니다. NAS 설정 파일을 그대로 복사하면 `age not found`로 실패합니다.

`SKIP_DB_SNAPSHOT=1`은 PC 스냅샷이 불가능한 긴급 상황 전용 우회입니다. 이 경우 직전에 NAS에서 `pg-backup.sh backup --kind pre-migrate`를 실행해 `backup OK`를 확인합니다.

### 4.6. DB 전송 암호화 (SSL)
- 서버: `ssl=on`(`ALTER SYSTEM`, `postgresql.auto.conf`), 자체 서명 인증서 `data/18/docker/server.crt|key`(CN=NAS DDNS, 10년, 키는 999:999 600).
- `pg_hba.conf` 외부 규칙이 `hostssl all all all scram-sha-256` ➔ **평문 접속 거부**(`no encryption`). 컨테이너 내부 소켓/루프백은 `trust` 유지.
- 모든 접속 URL(GitHub Secret `PROD_DATABASE_URL`/`DATABASE_URL`, `backend/.env`)은 `sslmode=require` 이상.
- 한계: `require`는 암호화만 하고 서버 신원은 검증하지 않습니다. 강화하려면 `server.crt`를 Lambda에 배포하고 `sslmode=verify-full`로 전환합니다(템플릿·코드 변경 필요).
- 인증서 만료(10년) 전 교체: 새 키/인증서 생성 ➔ 같은 경로에 덮어쓰기 ➔ `SELECT pg_reload_conf();`

#### 후속 작업
- [ ] 옛 컨테이너 `postgres-1` + 익명 볼륨 `b25d9e…` 삭제 (2026-12-15 이후, `docker rm postgres-1` ➔ `docker volume rm <이름>`)
- [ ] 모니터링: `pg_stat_archiver.failed_count`, 최근 백업 시각, 디스크 사용률 알림
- [ ] `sslmode=verify-full`
- [ ] DR 역할 배포(`make setup-db-backup`) 후 [EC2 전환 리허설](./DB_DR_EC2_RUNBOOK.md#8-리허설-분기-1회-운영-영향-없음) 1회

---
*문서 최종 업데이트: 2026-12-01*
