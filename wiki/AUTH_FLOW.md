# 🔐 인증 아키텍처 & OAuth 플로우 (Google · X)

[⬅️ 홈으로 돌아가기](./Home.md) | [관련 문서: 이메일 인증 가이드](./EMAIL_VERIFICATION_GUIDE.md) | [API 상세 설계서](./API_SPECIFICATION.md)

프론트엔드(React)와 서버리스 백엔드(AWS Lambda, Go 표준 라이브러리) 환경에서의 소셜 인증(Google OAuth 2.0 & X OAuth 2.0 PKCE) 및 계정 연동 아키텍처입니다.

## 📌 1. Google OAuth 2.0 로그인·연동
- **프론트엔드 (React):** `@react-oauth/google`의 `useGoogleLogin`으로 구글로부터 `access_token`을 발급받아 백엔드에 전달합니다(요청 JSON 필드명은 스키마 호환을 위해 `idToken` 사용).
- **백엔드 (Go Lambda):** `PostAuthGoogle` 핸들러(`isAccessToken = true`)가 Google UserInfo API(`https://www.googleapis.com/oauth2/v3/userinfo`, `VerifyGoogleAccessToken`)로 토큰을 검증한 뒤 자체 JWT(`Access Token` JSON 바디 + `Refresh Token` `HttpOnly` 쿠키)를 발급합니다. 신규 가입 시 `is_email_verified = true`로 생성됩니다.
- **이메일 신뢰 조건:** 신규 가입은 Google이 `email_verified = true`로 응답한 경우에만 허용합니다(아니면 `403 GOOGLE_EMAIL_NOT_VERIFIED`). 같은 이메일의 **인증된** 계정이 있으면 자동 병합하지 않고 `409 GOOGLE_EMAIL_ALREADY_REGISTERED`(이메일 로그인 후 프로필 설정에서 연동)를 반환합니다.
- **미인증 이메일 가입 인수:** 누군가 같은 이메일로 이메일 가입만 하고 인증하지 않은 계정(`is_email_verified = false`, Google/X 미연동)은 이메일 소유가 확인된 Google 계정이 인수합니다(`ClaimPendingUser`): 비밀번호 제거, 선점자가 정한 닉네임을 `user_<4hex>`로 교체, Google 연동, 인증 완료, `token_version + 1`, 대기 중 인증 코드 삭제. 미인증 계정은 로그인할 수 없으므로 작성 콘텐츠가 없습니다. X 로그인의 확인 이메일(`confirmed_email`)도 같은 규칙입니다.

---

## 🗺️ 시퀀스 다이어그램 (Sequence Diagram)

```mermaid
sequenceDiagram
    autonumber
    actor User as 사용자
    participant React as Frontend (React)
    participant Google as Google OAuth / UserInfo
    participant Lambda as Backend (Go Lambda)
    participant DB as PostgreSQL

    Note over User, DB: 1단계: 구글 인증 및 Access Token 획득
    User->>React: 구글 로그인 버튼 클릭
    React->>Google: 인증 요청 (useGoogleLogin)
    Google-->>React: 구글 access_token 반환

    Note over User, DB: 2단계: 서비스 자체 토큰 발급
    React->>Lambda: POST /auth/google<br>(body: { idToken: access_token })
    Lambda->>Google: GET /oauth2/v3/userinfo 검증<br>(VerifyGoogleAccessToken)
    Google-->>Lambda: 검증 완료 및 sub/email 반환
    Lambda->>DB: 사용자 정보 조회 (google_id / email)
    alt 신규 사용자일 경우
        Lambda->>DB: 새 사용자 레코드 생성 (is_email_verified = true)
    end
    Lambda->>Lambda: 자체 AccessToken(15m) & RefreshToken(7d) 생성 (HS256 JWT)
    Lambda-->>React: AccessToken (JSON) + RefreshToken (HttpOnly Cookie) 반환

    Note over User, DB: 3단계: API 통신
    React->>Lambda: 보호된 API 요청<br>(Header: Authorization: Bearer <AccessToken>)
    Lambda->>Lambda: AuthMiddleware: AccessToken 검증 (type != x_reauth, refresh)
    Lambda-->>React: API 응답
```

---

## 🛠️ 백엔드(Go) 구현 핵심 포인트

**1. Google 토큰 검증**
현재 `POST /auth/google` 핸들러와 구글 계정 연동·재인증은 프론트엔드 `useGoogleLogin`이 발급하는 `access_token`을 `VerifyGoogleAccessToken`(Google `/oauth2/v3/userinfo`)으로 검증하며, 필요 시 `google.golang.org/api/idtoken`을 사용하는 `VerifyGoogleIDToken` 경로도 `AuthService`에 준비되어 있습니다.

**2. 자체 JWT 토큰 설계 (`auth_service.go`)**
- `Access Token`: 유효기간 **15분 (`TokenExp`)**. JSON 바디로 전달되어 프론트엔드 메모리(`src/lib/axios.ts`)에만 보관되며 매 보호된 API 요청의 `Authorization: Bearer` 헤더로 검증됩니다.
- `Refresh Token`: 유효기간 **7일 (`RefreshExp`)**. HS256 JWT(`type="refresh"`, `tv` = `users.token_version`, `jti` = `refresh_tokens.id`)를 **`HttpOnly` 쿠키**에 저장하며, `POST /auth/refresh` 시 새 토큰으로 교체(회전)되고 `POST /auth/logout` 및 `DELETE /users/me` 시 쿠키를 즉시 만료(`MaxAge = -1`)시킵니다. (로그아웃/탈퇴 시 프론트엔드 `AuthContext`에서도 `/users/me*` 및 개인화 `GET /events` 캐시를 함께 비웁니다.)
- **서버측 무효화**: 갱신 시 유저 존재 여부와 `tv == users.token_version`을 확인합니다. 로그아웃·비밀번호 변경은 `token_version`을 올려 해당 계정의 모든 기기 Refresh Token을 무효화합니다(비밀번호 변경 시 현재 기기에는 새 쿠키 발급). 탈퇴한 유저의 토큰은 유저 조회 실패로 거부됩니다. `tv`가 없는 기존 토큰은 `0`으로 간주합니다.
- **Refresh Token 회전·재사용 탐지 (`000032`)**: 발급할 때마다 `refresh_tokens`에 `jti`를 기록하고, 갱신 시 1회용으로 소비합니다(`UseRefreshToken`). 기존 토큰 소비와 새 토큰 기록은 한 트랜잭션이라, 갱신이 5xx로 실패하면 기존 토큰은 미사용으로 남아 재시도가 재사용으로 오판되지 않습니다. 이미 쓰인 토큰이 30초(`refreshReuseGraceSeconds`, 여러 탭의 동시 갱신 허용) 뒤에 다시 오면 탈취로 보고 `token_version`을 올려 그 유저의 모든 세션을 끊습니다. 기록에 없는 `jti`는 `401`. `jti`가 없는 배포 이전(2026-12-05) 토큰은 버전만 확인하므로 만료(최대 2026-12-12)까지 재사용 탐지 없이 반복 사용될 수 있습니다. 그 이후에는 `jti` 없는 토큰을 거부하도록 이 분기를 제거해야 합니다. 만료된 행은 같은 유저의 다음 발급 때 지워집니다.
- **JWT 검증 (`service.ParseJWT`)**: Access·Refresh·X 재인증 토큰 모두 HS256만 허용하고 `exp`가 없으면 거부합니다. 형식이 잘못된 `Authorization` 헤더 값은 로그에 남기지 않습니다.
- **프론트엔드 자동 갱신 (`src/lib/axios.ts`)**: `Authorization`을 실은 요청이 `401`이면 `POST /auth/refresh`를 단일 비행(single-flight)으로 한 번 호출하고 새 토큰으로 원 요청을 재시도합니다. 갱신이 `401`이면 `AuthContext.clearPrivateClientState()` 후 세션 만료 안내를 띄우고, `5xx`·네트워크 오류면 세션을 유지합니다. `/auth/*` 요청은 대상에서 제외됩니다.

**3. 표준 라이브러리(`net/http`) 기반 미들웨어**
보호된 엔드포인트(예: 프로필 조회, 마커 생성 등)에 접근할 때 토큰을 검사할 수 있도록, Go의 표준 `http.Handler`를 감싸는 미들웨어(Middleware) 패턴을 작성해야 합니다.

```go
// 미들웨어 예시 뼈대
func AuthMiddleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        // 1. Authorization 헤더 파싱
        // 2. JWT 서명 검증 및 만료 시간 확인
        // 3. context.WithValue를 이용해 파싱된 유저 정보를 Request Context에 담아 전달
        next.ServeHTTP(w, r)
    })
}
```

---

## 🐦 X (Twitter) OAuth 2.0 + PKCE (Confidential Client / BFF) 플로우

X OAuth 2.0은 브라우저(SPA)에서 직접 토큰을 교환하지 않고, **백엔드(Go Lambda)가 Confidential Client로 동작**하며 `client_secret`과 PKCE `code_verifier`를 서버 측에 보관합니다.

### 📌 핵심 설계 요약
- **OAuth State & PKCE 저장소**: 프로덕션(AWS Lambda)에서는 **DynamoDB(`OAuthStatesTable`, TTL + `DeleteItem` 조건부 원자 소비)**를 사용하여 컨테이너 간 상태 공유와 1회성 소비를 보장합니다. 로컬 개발 환경(`ENV=local` / 비-Lambda)에서는 `InMemoryOAuthStateStore`로 동작하며, 비-로컬 환경에서 `DYNAMODB_OAUTH_STATE_TABLE`이 누락되면 fail-closed 됩니다.
- **이메일 미수집 기본 정책**: 기본 스코프(`users.read tweet.read`)로 동작하므로 이메일 없이도 가입·연동이 가능합니다 (`users.email = NULL`). `X_REQUEST_EMAIL=true`로 설정한 경우에만 `confirmed_email`을 추가 요청합니다.
- **자동 닉네임 생성**: X 신규 가입 시 X `@username` 기반으로 2~30자 유니크 닉네임을 자동 생성(충돌 시 `_<4hex>` 접미사 부여)하며, 이후 프로필 설정에서 변경할 수 있습니다.
- **같은 탭 리다이렉트**: 팝업을 쓰지 않습니다. X 페이지가 보내는 `Cross-Origin-Opener-Policy`가 opener 연결을 끊어, 부모 창이 팝업의 완료와 닫힘을 구별할 수 없기 때문입니다.

### 🗺️ 시퀀스 다이어그램 (로그인 / 연동 / 탈퇴 재인증)

```mermaid
sequenceDiagram
    autonumber
    actor User as 사용자
    participant React as Frontend (React / Popup)
    participant Lambda as Backend (Go Lambda)
    participant DDB as DynamoDB (OAuthStatesTable)
    participant X as X OAuth Server & API

    User->>React: X 로그인 / 계정 연동 / 탈퇴 재인증 클릭
    React->>Lambda: POST /auth/x/authorize (또는 /users/me/link-x|reauth-x/authorize)
    Lambda->>Lambda: state(32B) & PKCE code_verifier / code_challenge 생성
    Lambda->>DDB: PutItem(state_hash, provider="x", mode, code_verifier, user_id, expires_at)
    Lambda-->>React: { authorizeUrl }
    React->>X: 같은 탭에서 X 인가 페이지로 이동

    User->>X: 권한 승인
    X-->>React: /auth/x/callback?code=...&state=...
    Note over React: 팝업일 경우 BroadcastChannel로 부모 창에 { code, state } 전달 후 닫힘

    React->>Lambda: POST /auth/x/login (또는 /users/me/link-x | /users/me/reauth-x)
    Lambda->>DDB: DeleteItem(state_hash, Condition: provider="x" AND expires_at > now)
    Lambda->>X: POST /2/oauth2/token (Basic Auth client_secret + code + code_verifier)
    X-->>Lambda: X access_token
    Lambda->>X: GET /2/users/me
    X-->>Lambda: X user { id, name, username }
    Lambda-->>React: JWT 발급 (login) / 연동 완료 (link) / xReauthToken (reauth)
```

### 📊 Google vs X OAuth 아키텍처 비교

| 항목 | Google OAuth | X (Twitter) OAuth 2.0 |
| :--- | :--- | :--- |
| **클라이언트 유형** | Public SPA (`@react-oauth/google`) | **Confidential Client + PKCE (BFF)** (`internal/auth/x_oauth.go`) |
| **클라이언트 시크릿** | 사용 안 함 | **서버 전용** (`X_CLIENT_SECRET`, 브라우저 미노출) |
| **상태 저장소** | 라이브러리 내부 상태 처리 | **DynamoDB (`OAuthStatesTable`, TTL 10분)** / 로컬 인메모리 폴백 |
| **이메일 수집** | 필수 수집 | **이메일 없이 가입·연동 가능** (`email = NULL`, `X_REQUEST_EMAIL=true` 시 선택 수집) |
| **닉네임 초기화** | `user_<4hex>` 랜덤 닉네임 (이메일 비공개, 기존 이메일 닉네임은 `000029`에서 백필) | X `@username` 기반 2~30자 유니크 닉네임 자동 생성 (충돌 시 `_<4hex>`) |
| **브라우저 창 방식** | `@react-oauth/google` 팝업 | 같은 탭 풀페이지 리다이렉트 (`sessionStorage` 임시 상태) |

### 🛡️ 회원가입 · 로그인 · 계정 연동 · 탈퇴 보안 정책

1. **X 회원가입 및 로그인 (`POST /auth/x/authorize` ➔ `POST /auth/x/login`)**
   - 불변 식별자인 **`x_id`**를 기준으로 계정을 조회하며, 표시 핸들인 `x_username`이 변경된 경우 로그인 시 자동 동기화합니다.
   - `is_banned = true` 계정도 로그인·열람은 가능하며(이메일·Google·X 공통), 등록·수정·삭제·투표 등 쓰기 동작만 `403`으로 차단됩니다.
   - 기본 스코프(`users.read tweet.read`)에서는 이메일을 요청하지 않으므로 `users.email = NULL`, `is_email_verified = false`로 가입됩니다. 이메일이 없는 계정은 이메일+비밀번호 로그인을 할 수 없으므로 프로필 설정에서 비밀번호 설정이 비활성화되며 백엔드(`PUT /users/me/password`)에서도 차단됩니다 (`400 EMAIL_REQUIRED_FOR_PASSWORD`).
   - `X_REQUEST_EMAIL=true`로 확인된 이메일(`confirmed_email`)을 받은 경우에도 기존 **인증된** 계정과 충돌하면 자동 병합하지 않고 `409 EMAIL_CONFLICT`를 반환해 계정 탈취(Account Takeover)를 방지합니다. 같은 이메일의 미인증 이메일 가입은 인수합니다(Google과 동일).

2. **X 계정 연동 및 연동 해제 (`link-x` / `unlink-x`)**
   - 연동은 로그인한 상태에서만 시작(`POST /users/me/link-x/authorize`)할 수 있으며, `state_hash` 레코드에 `user_id`를 바인딩해 다른 사용자의 콜백 탈취(CSRF)를 차단합니다.
   - 이미 다른 계정에 연결된 X 계정이면 `409 X_ACCOUNT_CONFLICT`, 이미 현재 계정에 X가 연동되어 있으면 `400 X_ALREADY_LINKED`를 반환합니다.
   - **마지막 로그인 수단 해제 방지 (Lockout Prevention)**: `unlink-x` 및 `unlink-google` 모두 **사용 가능한 다른 로그인 수단**(Google/X 연동 또는 `email != NULL AND is_email_verified AND password_hash != NULL`)이 남아있는 경우에만 해제를 허용하며, 마지막 수단인 경우 `400 CANNOT_UNLINK_LAST_AUTH`로 거부합니다.

3. **회원 탈퇴 재인증 (`reauth-x` ➔ `DELETE /users/me`)**
   - 비밀번호가 없는 X 전용 계정(또는 Google+X 무비밀번호 계정)이 탈퇴할 때는 X 재인증(`mode="reauth"`)을 거쳐 **5분 유효·단일 목적 HS256 JWT(`type="x_reauth"`, `xReauthToken`)**를 발급받아 제출합니다.
   - 재인증 시 로그인한 계정과 다른 X 계정으로 인증하면 `403 X_ACCOUNT_MISMATCH`로 거부됩니다.
   - `AuthMiddleware`는 `type="x_reauth"` 또는 `type="refresh"` 토큰이 일반 API `Authorization: Bearer` 헤더로 오용되지 않도록 차단합니다.

4. **프론트엔드 리다이렉트 동작 (`lib/xOAuth.ts`, `pages/XOAuthCallbackPage.tsx`)**
   - 백엔드가 내려준 `authorizeUrl`이 `https://x.com` 또는 `https://twitter.com`인지 검증한 뒤(오픈 리다이렉트 방지), `sessionStorage`(`eventer_x_oauth_pending`)에 `{ mode, state, returnTo }`를 저장하고 같은 탭에서 이동합니다.
   - 복귀 시 `XOAuthCallbackPage`는 저장된 `state`와 일치하는지 확인하고, `link`/`reauth` 모드일 경우 `AuthProvider`가 `POST /auth/refresh`로 메모리에 `accessToken`을 복구(`isLoading === false`)할 때까지 대기한 뒤 후속 API를 호출합니다. 완료 후 `login`/`link`는 시작했던 페이지(`returnTo`)로, `reauth`(탈퇴)는 홈으로 이동합니다.
   - **Axios 401 세션 보호**: X OAuth `state` 만료나 토큰 교환 실패 시 백엔드는 `401` 대신 `400` (`X_OAUTH_STATE_INVALID`, `X_OAUTH_EXCHANGE_FAILED`)을 반환하여, 로그인된 사용자의 메모리 `accessToken`이 인터셉터에 의해 초기화되지 않도록 보호합니다.
