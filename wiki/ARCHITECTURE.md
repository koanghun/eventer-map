# 🏗️ Eventer Map 시스템 아키텍처 (System Architecture)

[⬅️ 홈으로 돌아가기](./Home.md) | [관련 문서: 기술 스택](./TECH_STACK.md) | [AWS 배포 가이드](./AWS_DEPLOYMENT_GUIDE.md)

이 문서는 Eventer Map의 **API-First 풀스택 아키텍처**, 백엔드 4계층 구조, 그리고 프론트엔드 상태·폼·지도 연동 설계를 설명합니다.

---

## 1. 🌐 전체 시스템 및 코드 생성 흐름 (Single Source of Truth)

본 프로젝트는 **OpenAPI 명세서(`backend/api/openapi.yaml`)**와 **SQL 정의(`backend/db/migration/`, `backend/db/query/`)**를 단일 진실 공급원으로 삼아 백엔드와 프론트엔드 코드를 자동 생성합니다.

```mermaid
flowchart LR
    subgraph DB_Layer["데이터베이스 & 상태 저장소"]
        SQLFiles[("SQL 정의<br/>(db/migration & db/query)")]
        SQLC{{"sqlc"}}
        DB[(PostgreSQL / NAS)]
        DDB[(DynamoDB<br/>OAuthStatesTable)]
        S3[("AWS S3<br/>(MediaBucket)")]
    end

    subgraph Backend_Layer["백엔드 (Go net/http 4계층)"]
        Handler["Handler 계층<br/>(internal/handler)"]
        Service["Service 계층<br/>(internal/service)"]
        Repo["Repository 계층<br/>(internal/repository)"]
        Support["인프라 지원 계층<br/>(auth / storage / mailer)"]
    end

    GoCodegen{{"oapi-codegen"}}
    OpenAPI[("OpenAPI 3.0 명세서<br/>(backend/api/openapi.yaml)")]
    Orval{{"Orval"}}

    subgraph Frontend_Layer["프론트엔드 (React + TypeScript)"]
        TSQuery["TanStack Query v5<br/>(src/api/generated)"]
        Zustand["Zustand<br/>(src/store)"]
        UI["사이드바 폼 & Google Map<br/>(EventFormPane / ArtistFormPane / VenueFormPane)"]
    end

    SQLFiles -->|"스키마/쿼리 파싱"| SQLC
    SQLC -->|"타입 안전 Go 코드 생성"| Repo
    Handler --> Service --> Repo
    Service --> Support
    Repo <-->|"Prepared SQL 실행"| DB
    Support <-->|"OAuth PKCE/State"| DDB
    Support <-->|"프로필 이미지 업로드"| S3

    OpenAPI -->|"명세 로드"| GoCodegen
    GoCodegen -->|"ServerInterface & 모델 생성"| Handler

    OpenAPI -->|"명세 로드"| Orval
    Orval -->|"TS 모델 & Query Hooks 생성"| TSQuery

    UI <--> TSQuery
    UI <--> Zustand
    TSQuery -.->|"HTTP (customInstance)"| Handler
```

---

## 2. 📂 백엔드 4단계 계층 구조 (`backend/`)

모든 의존성은 **Handler ➔ Service ➔ Repository** 단방향으로만 흐릅니다.

### 1) `cmd/server/` (진입점 & 의존성 주입)
- 환경변수 로드, 서버리스 환경에 최적화된 PostgreSQL 커넥션 풀 초기화(`MaxOpenConns=2`, `MaxIdleConns=1`, `ConnMaxLifetime=5m`, `ConnMaxIdleTime=1m`), `Repository ➔ Service ➔ Handler` 조립 및 로컬(`net/http`)/AWS Lambda 프록시 실행을 담당합니다.
- `SERVER_MODE=share-preview`일 때는 API 대신 공유 미리보기 라우트(`internal/sharepreview`)만 `Logger` 미들웨어와 함께 등록합니다. AWS에서는 같은 바이너리를 `SharePreviewFunction`(Lambda Function URL, CloudFront `/e/*`)으로 배포합니다. 두 모드 모두 페이로드 형식 2.0 이벤트(HTTP API · Function URL)를 `httpadapter.NewV2`로 처리합니다.

### 2) `internal/middleware/` (공통 처리 계층)
- 표준 `http.Handler` 래핑 패턴으로 구현되어 있습니다.
  - `logger.go`: 요청 메서드, 경로, 소요 시간 로깅
  - `auth.go`: `Authorization: Bearer <token>` 검증(`x_reauth`/`refresh` 토큰 오용 차단) 및 `context.WithValue`를 통한 `UserIDKey` 주입
  - `cors.go`: 브라우저 CORS 헤더 및 Preflight(`OPTIONS`) 처리

### 3) 인프라 지원 계층 (`internal/auth/`, `internal/storage/`, `internal/mailer/`)
- **`internal/auth/`**:
  - `x_oauth.go`: X OAuth 2.0 Confidential Client (Basic Auth + PKCE `S256` 코드 검증기/챌린지 생성, 토큰 교환, `/2/users/me` 프로필 조회)
  - `oauth_state_store.go`: `OAuthStateStore` 인터페이스 구현체 — 프로덕션용 `DynamoDBOAuthStateStore` (TTL + 조건부 `DeleteItem` 원자 1회 소비) 및 로컬(`ENV=local` / 비-Lambda) 전용 `InMemoryOAuthStateStore`
- **`internal/storage/`**: AWS S3 (`MediaBucket`) 기반 출연자 프로필 이미지 업로드 (`Uploader`)
- **`internal/mailer/`**: 다국어(`ko`, `ja`, `en`, `zh`) 이메일 인증 코드 발송 (`SMTPMailer` 및 로컬/미설정 시 콘솔 출력 `MockMailer`)
- **`internal/sharepreview/`**: SNS 크롤러용 공유 미리보기 HTML(`GET /e/{eventId}`). `EventService.GetEventDetail`로 이벤트를 읽어 `html/template`으로 Open Graph / X Card 메타 태그(제목, `날짜 시각 · 공연장 · 출연자 최대 3명`, 첫 출연자 프로필 이미지, `twitter:card=summary`)를 렌더링하고 `meta refresh`로 SPA 딥링크(`/?eventId=…&start=…&end=…`)로 보냅니다. OpenAPI 밖의 HTML 라우트라 `ServerInterface`를 거치지 않습니다. 잘못된 ID나 없는 이벤트는 `/`로, DB 오류는 `Cache-Control: no-store`와 함께 해당 이벤트 딥링크로 `302` 리다이렉트합니다.

### 4) `internal/handler/` (표현 계층)
- `oapi-codegen`이 생성한 `openapi.gen.go`의 `ServerInterface`를 도메인별 파일(`common_handler.go`, `event_handler.go`, `thread_handler.go`, `artist_handler.go`, `venue_handler.go`, `credit_handler.go`, `auth_handler.go`, `user_handler.go`)에서 구현합니다.
- 요청 파라미터/바디 파싱 및 입력값 검증(필수값, 본문 및 문자열 길이, 바디 크기 제한(`4096B` read 요청 포함), 위경도 범위, 이미지 MIME/용량, `GET /events`의 `myAction`·`followingArtists`·`artistId`·`createdAfter` 충돌 및 인증 여부 등)만 수행하고 비즈니스 로직은 `Service`에 위임합니다.
- 이벤트·아티스트·공연장 단건/목록 조회 핸들러에서는 `CreditService.MaybeProcessSustainedLifecycle` 지연 평가 트리거 및 로그인 유저의 개인 신용 투표 상태(`myCreditScore`) 주입을 함께 수행합니다.

### 5) `internal/service/` (비즈니스 계층)
- HTTP 객체(`http.Request` 등)에 의존하지 않는 순수 Go 도메인 로직을 수행합니다.
- 유저 권한(`ADMIN` 여부)에 따른 등록 상태 결정(`PENDING` vs `APPROVED`), 이벤트 평점 등록/수정/삭제(`RateEvent` / `DeleteRate`) 및 이벤트 수정 시 공연장·출연자의 평균 평점 캐시(`rating_sum`, `rating_count`) 재계산, 스레드 복합 커서 인코딩/디코딩, 본인 스레드 추천 방지, 트랜잭션 처리를 담당합니다.
- 데이터 신뢰도 도메인(`credit_service.go`)에서는 3대 엔티티의 1인 1표 신용 점수 투표(`VoteEntityCredit`), 공인(`APPROVED`) 엔티티에 대한 필드별 개별 수정 리퀘스트 분리 등록·삭제·신뢰 점수 투표 및 임계치(신용 점수 + 1, `+5`~`+10` / `<= -5`) 도달 시 24시간 대기 없는 즉시 반영·삭제(`CreateModificationRequest`, `VoteModificationRequestTrust`, `ApplyModificationRequestByAdmin`), 그리고 AWS Lambda 환경에서 상주 고루틴 없이 동작하는 `atomic.Int64` CAS 기반 30초 스로틀링 지연 평가(`MaybeProcessSustainedLifecycle` ➔ 24시간 지속 `PENDING` 엔티티 승격/삭제)를 수행합니다. 상세 정책은 [데이터 신뢰도 시스템 문서](./DATA_GOVERNANCE_AND_CREDIT_POLICY.md)를 참고하세요.
- 이벤트 조회(`event_service.go` `ListEvents`)에서는 일반 지도 조회(`ListEvents`), 내 북마크/참가 조회(`ListMyActionEvents`), 팔로우한 출연자 이벤트 조회(`ListFollowingArtistsEventsForMap`, 선택적 `CreatedAfter` 스냅샷 필터 포함) 경로를 분기하며, 개인화 필터의 인증 누락·충돌 조합에 대해 fail-closed 에러를 반환합니다.
- 팔로우 아티스트 피드(`artist_service.go` `GetFollowingArtistsEventFeed`, `UpdateLastArtistFeedCheckedAt`)는 `unreadOnly` 목록·미확인 카운트·기준 타임스탬프(`checkedAt`, `fetchedAt`) 조회와 `readBefore` 상한 클램핑 읽음 갱신을 처리합니다.
- 인증/계정 도메인(`auth_service.go`, `x_auth_service.go`, `user_service.go`)에서는 이메일 인증 코드 검증, Google/X OAuth 로그인·계정 연동·해제(마지막 로그인 수단 해제 방지), 이메일 없는 X 가입(`NULL` 이메일 + 유니크 닉네임 자동 생성), 탈퇴 재인증 검증을 수행합니다.

### 6) `internal/repository/` (데이터 접근 계층)
- `sqlc`가 `db/migration/*.sql`과 `db/query/*.sql`을 컴파일 타임에 검증하여 자동 생성한 패키지입니다.

---

## 3. 🎨 프론트엔드 좌측 사이드바, 개인화 필터 & 지도 연동 아키텍처 (`frontend/`)

- **X OAuth 리다이렉트 (`lib/xOAuth.ts`, `pages/XOAuthCallbackPage.tsx`)**: `sessionStorage` 임시 상태(`mode`, `state`, `returnTo`)를 저장하고 같은 탭에서 X로 이동한 뒤, 콜백 페이지에서 인증을 마치고 시작했던 페이지로 돌아갑니다. X의 COOP 헤더 때문에 팝업 방식은 쓰지 않습니다.
- **세션 종료·탈퇴 시 비공개 캐시 격리 (`context/AuthContext.tsx`)**: 로그아웃 및 회원 탈퇴 시 `clearPrivateClientState()`로 `/users/me*`(알림 피드 포함) 및 개인화 `GET /events`(`myAction`, `followingArtists`) TanStack Query 캐시를 즉시 제거하고 메모리 `accessToken`을 초기화합니다.
- **헤더 신규 이벤트 알림 & 스냅샷 연동 (`AppContent.tsx`, `ArtistNotificationBell.tsx`)**:
  - 로그인 상태일 때 헤더 우측 상단에 알림 아이콘과 미확인 카운트 배지(`99+` 상한)를 표시하고, `GET /users/me/following-artists/events?unreadOnly=true` (`staleTime: 60s`)로 신규 예정·타인 등록 이벤트를 조회합니다.
  - **팝오버 구성**: 미확인 이벤트가 1건 이상일 때만 팝오버 **최상단**에 `'전체 신규 이벤트 확인'` 항목을 노출하고(0건일 때는 빈 상태 안내), 아래에 최신 등록순 신규 이벤트 목록(매칭 출연자명, 공연장, 시작 시각, 등록 경과 시간)과 헤더 `'모두 읽음'` 버튼을 제공합니다.
  - **개별 이벤트 클릭 (방안 A)**: 읽음 처리 없이 배지를 유지한 채 `useEventStore.selectEvent`로 좌측 사이드바 `EventDetailPane`을 열고 지도를 해당 좌표로 포커싱합니다.
  - **`'전체 신규 이벤트 확인'` 클릭 (스냅샷 패턴)**: 읽음 처리 전 기준 시각(`checkedAt`)을 `/?followingArtists=true&newEventsSince=...` URL 파라미터로 넘겨 지도와 좌측 사이드바(`EventList`)에 모든 신규 이벤트를 유지·표시(`fitBounds`)하고, 동시에 `fetchedAt`을 `readBefore`로 전달해 `POST /users/me/following-artists/events/read` 낙관적 업데이트로 헤더 배지를 즉시 `0`으로 갱신합니다.
  - **캐시 무효화 연동**: 출연자 팔로우/언팔로우(`EntityInfoCard.tsx` `invalidateFollowCaches`) 및 이벤트 생성·수정(`EventFormPane.tsx`) 시 알림 피드 쿼리 키를 함께 무효화합니다.

지도 화면(`MapPage.tsx`)은 **좌측 사이드바 패널(`md:w-[20%]`)**과 **우측 인터랙티브 지도(`EventMap.tsx`, `md:w-[80%]`)**로 구성됩니다.

### 1) 좌측 사이드바 단일 컨테이너 전환 & 통합 검색 구조
좌측 사이드바는 별도의 모달 팝업을 띄우지 않고, 상황에 따라 패널 컴포넌트를 매끄럽게 전환합니다:
- **기본 목록 & 통합 필터 뷰**:
  - **기간 필터 (`DatePicker.tsx`)**: 범위 드래그 선택, 빠른 기간 프리셋(`오늘` / `일주일 후` / `한달 후`), 개방형 시작일 표기(`{{date}} 이후`), 기간/종료일 초기화(`allDatesLabel`, `clearLabel`) 지원.
  - **출연자 & 공연장 통합 검색 (`ArtistSearch.tsx`)**: `GET /artists`와 `GET /venues/search`를 동시에 디바운스(`300ms`) + IME(`isComposing`) 가드로 자동완성 조회하고, 선택 시 URL 쿼리(`artistId`/`venueId`, 기본 6개월 범위)와 동기화합니다.
  - **엔티티 정보 & 다중 출연자 접힘 카드 (`EntityInfoCard.tsx`)**:
    - 단일 출연자 선택 시 **`ArtistInfoCard`**가 기본 펼침 상태로 표시되어 팔로우 토글, 팔로워 목록 팝오버, 동명이인 설명(`disambiguation`), 상태 배지(`EntityStatusBadge`) 및 **`CreditVoteSection.tsx` / `ModificationRequestsSection.tsx`(`APPROVED` 전용)**를 제공합니다.
    - 공연장 선택 시 **`VenueInfoCard`**가 표시되어 주소, Google Maps 이동, 지도 포커싱(`setMapCenterTarget`), 수용 인원, 관련 링크(`RelatedLinkBadge.tsx`), 상태 배지(`EntityStatusBadge`) 및 **`CreditVoteSection.tsx` / `ModificationRequestsSection.tsx`(`APPROVED` 전용)**를 제공합니다.
    - 프로필 팝오버의 `'팔로우한 출연자'` 모드에서는 복수 출연자가 검색되므로 **`FollowingArtistsInfoCard`**(`EntityInfoShell` 기반)가 **`defaultCollapsed = true`('접어서 숨김')** 상태로 렌더링되어 이벤트 리스트 가시성을 우선 확보하며, 헤더 클릭 시 펼쳐 팔로우 목록/언팔로우를 관리할 수 있습니다.
  - **프로필 팝오버 개인화 & 신규 알림 맵 필터 (`UserProfile.tsx` + `ArtistNotificationBell.tsx` + `MapPage.tsx`)**:
    - 프로필 아이콘 팝오버에서 **`북마크한 이벤트` (`?myAction=bookmarked`)**, **`참가한 이벤트` (`?myAction=attending`)**, **`팔로우한 출연자` (`?followingArtists=true`)** 필터를 전환할 수 있고, 헤더 알림 팝오버의 `'전체 신규 이벤트 확인'` 클릭 시 **`?followingArtists=true&newEventsSince=<ISO8601>`** 모드로 진입합니다.
    - `myAction` 모드는 과거+예정 전체 기간을 기본 조회(날짜 필터로 축소 가능), 일반 `followingArtists` 모드는 검색일(기본 오늘) 이후 전체(`startDate = today`, `endDate = undefined`)를 기본 조회하며, `newEventsSince` 모드는 `newEventsSince` 유효성 검증 후 `startDate`/`endDate` 강제 없이 `createdAfter`로 미종료 신규 이벤트만 조회하고 상단 배너에 `'팔로우 전체 보기'` 전환 및 해제 버튼을 제공합니다.
    - 엔티티 필터 또는 개인화 필터 활성화 시 지도 바운딩 박스 제한을 해제하고, [`EventMap.tsx`](./ARCHITECTURE.md)에서 `activeFilterKey`(`followingArtists:new:<timestamp>` 포함)·`isFilterDataReady`에 맞춰 결과 좌표로 자동 `fitBounds` / `panTo`를 수행합니다.
  - **이벤트 목록 (`EventList.tsx`)**: 필터 상태별 빈 목록 안내 문구(`emptyTitle`/`emptyDescription`) 및 참가자 수 뱃지를 표시합니다.
- **이벤트 상세 뷰 (`EventDetailPane.tsx`)**:
  - 지도 마커(`SingleEventInfoWindow`, `GroupEventInfoWindow`) 또는 리스트에서 이벤트 선택 시 상세 정보, 출연자(`공식 이름 (식별 설명)`), 공연장, 관련 링크(`RelatedLinkBadge.tsx`: 티켓 피아·e+·로손티켓·TIGET·LivePocket·X 등 공식 도메인 배지 및 `getSafeExternalUrl` 안전 링크 검증)를 표시하며, 출연자/공연장 클릭 시 즉시 6개월 일정 검색으로 연동됩니다.
  - **이벤트 공유 (`lib/share.ts`)**: 기본 정보 아래 `'링크 복사'`(`navigator.clipboard`)와 `'X에 공유'` 버튼을 제공합니다. 공유 URL은 `https://<도메인>/e/{eventId}`이며, X 공유는 X API가 아닌 **Web Intent**(`https://x.com/intent/post?text=…&url=…`)로 브라우저에 로그인된 X 계정의 작성 화면을 엽니다(과금·OAuth 범위 추가 없음). 본문은 이벤트명(80자 제한), 📅 날짜·시작 시각, 📍 공연장, 🎤 출연자 해시태그 최대 3개(`toHashtag`: X가 인식하지 않는 공백·기호 제거, 중복·숫자만인 이름 제외), 사이트 해시태그(`#EventerMap`)로 구성됩니다.
  - **공유 링크 진입 (`hooks/useSharedEventDeepLink.ts`, `pages/SharedEventRedirectPage.tsx`)**: `MapPage`는 `?eventId=`로 진입하면 해당 이벤트를 선택해 상세 패널을 열고(모바일은 패널 뷰로 시작), 이벤트를 불러오면 공연장 좌표로 지도를 이동한 뒤 `eventId` 파라미터를 URL에서 제거합니다. `/e/:eventId` 라우트는 CloudFront가 없는 로컬 개발이나 미리보기 Lambda 장애 시 `/?eventId=…`로 넘겨 주는 대체 경로입니다.
  - 체크/참가 상태 3단계 원클릭 순환(`usePutEventsEventIdAction`, `0 ➔ 1(북마크) ➔ 2(참가)`) 낙관적 업데이트 및 참가자(`status=2`) 전용 평점 등록/수정/삭제(`usePostEventsEventIdRate`, `useDeleteEventsEventIdRate`) 지원.
  - **데이터 신뢰도 & 수정 요청 섹션 (`CreditVoteSection.tsx`, `ModificationRequestsSection.tsx`)**: 이벤트 기본 정보(`Title & Metadata`) 바로 아래에 기본적으로 접힌(`isExpanded = false`) 수정 리퀘스트 섹션을 배치하여, 펼쳤을 때 변경된 필드별(`타이틀`, `개연 시간`, `출연자` 등) 개별 항목에 `+1`/`-1`/`0` 신용 점수를 투표하고 필요 점수(`requiredTrustScore`, `+5`~`+10`) 도달 시 즉시 반영·삭제되도록 제공합니다. 일반 유저가 `APPROVED` 이벤트의 상단 `'수정'` 폼(`EventFormPane.tsx`)에서 저장하면 기존 값과의 diff만 추출해 자동으로 개별 수정 리퀘스트로 분리 등록합니다. 하단 `CreditVoteSection`은 엔티티 자체 신용 점수 투표를 제공합니다.
  - **이벤트 스레드 & 커뮤니티 서브 섹션 (`EventThreadSection.tsx`)**:
    - **추천순 랭킹 & BEST 뱃지**: 추천 수가 많은 고품질 스레드가 상단에 정렬되며 상위 스레드에 BEST 뱃지 표시
    - **커서 기반 무한 스크롤**: TanStack Query v5 `useInfiniteQuery`를 활용한 지연 로딩
    - **낙관적 업데이트 (Optimistic Update)**: 추천/추천 취소 토글 시 UI에 즉각 반영하고 오류 발생 시 롤백
    - **스레드 작성 & 본인 글 제어**: 1~1,000자 실시간 카운팅, 본인 작성 글 식별 및 삭제 확인 UI 제공 (XSS 방지를 위한 React JSX 안전 텍스트 바인딩)
- **새 이벤트/수정 폼 뷰 (`EventFormPane.tsx`)**:
  - 작성 중인 모든 폼 상태를 브라우저 `sessionStorage`(`eventer_map_event_form_draft`)에 실시간 보존합니다.
  - **`'회장'` 및 `'출연자'` 저부하 자동완성**:
    - `300ms` 디바운스 + IME 조합(`isComposing`) 가드 + TanStack Query 5분 캐시(`staleTime`)로 서버 부하를 최소화합니다.
    - 일치하는 항목이 없으면 자동완성 드롭다운 **최하단**에 `"{검색어}" 회장 추가` / `"{검색어}" 출연자 추가` 버튼을 노출합니다.
  - **신규 출연자 등록 서브 뷰 (`ArtistFormPane.tsx`)**:
    - 좌측 상단 `'뒤로가기'` 버튼, 공식 이름, 히라가나, 동명이인 구분용 식별 설명(`disambiguation`), 성별(`여성`/`남성`/`혼성`), 프로필 이미지(최대 5MB, JPG/PNG) 업로드를 지원하며, 등록 완료 시 이벤트 폼의 출연자 목록에 즉시 추가됩니다.
  - **신규 회장 등록 서브 뷰 (`VenueFormPane.tsx`)**:
    - 좌측 상단 `'뒤로가기'` 버튼, 장소 검색 자동 입력, 공식 이름, 주소, 위도/경도, 수용 인원, 관련 링크 입력을 지원합니다.
    - **장소 검색 & 지도 클릭 연동** (`src/lib/placeSearch.ts`):
      - 공연장 데이터(이름·주소·좌표)는 저장 가능한 **OpenStreetMap(ODbL)**에서만 가져옵니다. Google Maps는 지도 표시 전용이며, Places 콘텐츠는 저장하지 않습니다(Google 약관상 좌표 30일 캐시 제한).
      1. 장소 검색 자동 입력은 **Photon**(OSM 기반 자동완성) 공개 API를 씁니다. 공개 Nominatim은 자동완성 사용이 금지되어 있어 검색에 쓰지 않습니다. 결과에 `© OpenStreetMap contributors`를 표기합니다.
      2. 우측 지도(`EventMap.tsx`)를 직접 클릭하면 마커가 표시되면서 클릭 지점의 위도/경도와 **Nominatim 역지오코딩** 주소(앱 언어)가 폼에 반영됩니다.
      3. 좌표가 정해지면 `GET /venues/nearby`로 반경 100m 안의 기존 공연장을 보여 주어, 다른 언어 이름으로 등록된 같은 공연장의 중복 등록을 막습니다.
      4. 등록 완료 시 이벤트 폼으로 복귀하며 해당 회장이 즉시 선택됩니다.
