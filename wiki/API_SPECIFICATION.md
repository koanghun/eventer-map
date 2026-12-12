# 📖 Eventer Map - API 상세 설계서

[⬅️ 홈으로 돌아가기](./Home.md) | [관련 문서: Orval 가이드](./ORVAL_GUIDE.md)

본 문서는 Eventer Map 백엔드 서버(`backend/api/openapi.yaml`)의 전체 API 스펙을 도메인별로 정리한 명세서입니다.
클라이언트(React 프론트엔드)와의 연동 시 참고할 수 있도록 구성되었습니다.

---

## 1. 🔐 인증 & 유저 (Auth & Users)

모든 데이터 변경(생성, 수정, 삭제) 및 유저 특정 액션(평점, 참석, 팔로우) API는 인증된 사용자만 접근할 수 있습니다. JWT 기반의 접근을 통제하며 `Authorization: Bearer <accessToken>` 방식을 사용합니다.

| Method | Endpoint | Description | Auth Required |
| :--- | :--- | :--- | :---: |
| `POST` | `/auth/signup` | **자체 회원가입**: 이메일, 비밀번호, 닉네임으로 가입 요청 후 6자리 인증 코드를 발송합니다. | ❌ |
| `POST` | `/auth/signup/verify` | **이메일 인증**: 수신한 6자리 인증 코드를 검증하여 계정을 활성화하고 토큰을 발급합니다. | ❌ |
| `POST` | `/auth/signup/resend` | **인증 코드 재전송**: 미인증 계정에 대해 60초 쿨다운 체크 후 새 인증 코드를 발송합니다. | ❌ |
| `POST` | `/auth/login` | **자체 로그인**: 이메일과 비밀번호로 로그인하고 JWT(Access, Refresh Token)를 발급받습니다. | ❌ |
| `POST` | `/auth/google` | **구글 로그인/가입**: Google 토큰을 검증하여 로그인 또는 자동 가입을 처리합니다. | ❌ |
| `POST` | `/auth/x/authorize` | **X 로그인 인가 URL 발급**: X OAuth 2.0 PKCE 흐름용 `state`/`code_verifier`를 생성해 저장하고 `{ authorizeUrl }`을 반환합니다. | ❌ |
| `POST` | `/auth/x/login` | **X 로그인/회원가입 완료**: 콜백 `code`와 `state`를 1회 소비 검증 후 로그인(또는 이메일 없는/있는 신규 가입)을 처리하고 JWT를 발급합니다. | ❌ |
| `POST` | `/auth/refresh` | **토큰 갱신**: `HttpOnly` 쿠키의 Refresh Token으로 새 Access Token과 새 Refresh Token 쿠키를 발급받습니다(회전). 토큰 버전(`users.token_version`)이 맞지 않거나, 탈퇴한 유저이거나, 이미 쓰인 Refresh Token이 30초 뒤 재사용되면(이때 해당 계정의 모든 세션 무효화) `401`, 일시적 서버 오류는 `500`. 프론트엔드는 API가 `401`을 받으면 한 번 갱신 후 재시도하고, 갱신이 `401`이면 로그아웃 상태로 전환합니다. | ❌ |
| `POST` | `/auth/logout` | **로그아웃**: 유효한 Refresh Token이면 `users.token_version`을 올려 해당 계정의 모든 기기의 Refresh Token을 무효화하고 쿠키를 만료시킵니다 (이미 발급된 Access Token은 만료(15분)까지 유효). | ❌ |
| `GET` | `/users/me` | **내 프로필 조회**: `id`, `email`(이메일 없는 X 계정은 생략/null), `displayName`, `isGoogleLinked`, `isXLinked`, `xUsername`, `profileImageUrl`(없으면 null), `hasPassword`, `role`과 포인트 정보(`level`, `experience`, `currentLevelExperience`, `nextLevelExperience`, `tokens`)를 조회합니다. `tokens`는 UI에서 "UO"로 표기되는 보유량이며, 이미 소모한 양이 회수되면 음수(빚)로 응답합니다. 스레드·답글 작성자, 알림 actor, 신고 작성자·신고자(`author.level`, `author.isAdmin`, `author.isBot`, `author.profileImageUrl`)와 수정 리퀘스트(`authorLevel`, `authorIsAdmin`)에도 레벨/관리자 여부가 포함되며, 관리자는 레벨 대신 관리자 배지, AI 마스코트 봇(`role = BOT`)은 AI 배지로 표시됩니다. | 🟢 |
| `PATCH` | `/users/me` | **프로필 수정**: 표시 이름(닉네임)을 변경하고 갱신된 `UserProfile`을 반환합니다. | 🟢 |
| `DELETE` | `/users/me` | **회원 탈퇴**: 비밀번호 확인 또는 Google(`googleAccessToken`) / X(`xReauthToken`) 재인증 후 계정을 삭제합니다. | 🟢 |
| `PUT` | `/users/me/password` | **비밀번호 변경/설정**: 이메일이 등록된 계정에서 비밀번호를 변경·설정합니다 (이메일 없는 X 계정은 `400 EMAIL_REQUIRED_FOR_PASSWORD`, 새 비밀번호가 8자 미만이거나 영문·숫자를 모두 포함하지 않으면 `400 INVALID_PASSWORD`). 성공 시 다른 기기의 Refresh Token은 무효화되고 현재 기기에는 새 Refresh Token 쿠키가 발급됩니다. | 🟢 |
| `PUT` | `/users/me/profile-image` | **프로필 사진 등록·교체 (`multipart/form-data`)**: `profileImage`(최대 5MB, JPG/PNG, 해상도 16MP 이하, 디코드 메모리 추정 96MB 이하: progressive 4:4:4 JPEG는 약 6MP·16-bit PNG는 약 12MP까지, CMYK JPEG 거부)를 가운데 기준 정사각형으로 잘라 256px JPEG로 다시 인코딩해 `users/profiles/` 아래 새 키로 저장합니다(EXIF 등 메타데이터 제거, JPEG EXIF 회전값 반영). 이전 사진 객체는 삭제하고 갱신된 `UserProfile`을 반환. 형식·크기 오류 `400`, 정지 유저 `403`, 미디어 버킷 미설정 `503 PROFILE_IMAGE_STORAGE_UNAVAILABLE`. 봇 계정도 사용 가능. | 🟢 |
| `DELETE` | `/users/me/profile-image` | **프로필 사진 삭제**: `profileImageUrl`을 비우고 S3 객체를 삭제한 뒤 `UserProfile` 반환. 사진이 없어도 `200`. 정지 유저 `403`. 회원 탈퇴 시에도 사진 객체가 삭제됩니다. | 🟢 |
| `GET` | `/users/me/events` | **내 이벤트 액션 목록 조회**: 체크(`1`), 참가(`2`) 상태 및 내가 남긴 평점(`rating`)을 포함한 `UserEventAction[]`을 조회합니다. | 🟢 |
| `GET` | `/users/me/recap` | **연간 리캡**: `year`(생략 시 Asia/Tokyo 기준 올해, 2000~2100 외 `400`)에 참가(`status=2`)한 비거부 이벤트를 JST 연도 경계로 집계해 `UserRecap`(이벤트·공연장·지역·출연자 수, 월별 참가 수, 공연장/지역(JIS 도도부현 코드, 공연장 주소에서 추출)/출연자 상위 5개, 지도 애니메이션용 시작 시각순 `timeline`)을 반환합니다. | 🟢 |
| `POST` | `/users/me/link-google` | **구글 계정 연동**: 로그인된 계정에 Google 계정을 연동합니다. | 🟢 |
| `POST` | `/users/me/unlink-google` | **구글 계정 연동 해제**: 다른 사용 가능한 로그인 수단이 남아있는 경우 Google 연동을 해제합니다 (`400 CANNOT_UNLINK_LAST_AUTH`). | 🟢 |
| `POST` | `/users/me/link-x/authorize` | **X 계정 연동 인가 URL 발급**: 현재 로그인된 `user_id`가 바인딩된 PKCE/state를 생성해 `{ authorizeUrl }`을 반환합니다. | 🟢 |
| `POST` | `/users/me/link-x` | **X 계정 연동 완료**: `code`/`state` 및 `user_id` 일치 여부를 검증한 뒤 현재 계정에 `x_id`, `x_username`을 연동합니다. | 🟢 |
| `POST` | `/users/me/unlink-x` | **X 계정 연동 해제**: 다른 사용 가능한 로그인 수단이 남아있는 경우 `x_id`, `x_username`을 해제합니다. | 🟢 |
| `POST` | `/users/me/reauth-x/authorize` | **회원 탈퇴용 X 재인증 URL 발급**: 탈퇴 본인 확인용 X OAuth 2.0 인가 URL을 반환합니다. | 🟢 |
| `POST` | `/users/me/reauth-x` | **회원 탈퇴용 X 재인증 완료**: 연동된 동일 X 계정임을 검증한 뒤 단기(5분) `xReauthToken`을 발급합니다. | 🟢 |
| `GET` | `/users/me/following` | **내가 팔로우하는 유저 목록 조회** | 🟢 |
| `GET` | `/users/me/following-events` | **팔로우 유저 참가 이벤트 피드**: 내가 팔로우하는 유저가 참가(`status=2`)하는 이벤트 목록을 조회합니다. | 🟢 |
| `GET` | `/users/{userId}/followers` | **특정 유저의 팔로워 목록 조회**: `limit`/`offset` 기반으로 해당 유저의 팔로워(`UserProfile[]`)를 조회합니다. | ❌ |
| `GET` | `/users/me/following-artists` | **내가 팔로우하는 아티스트 목록 조회**: `limit`/`offset` 기반으로 팔로우 중인 아티스트(`Artist[]`)를 조회합니다. | 🟢 |
| `GET` | `/users/me/following-artists/events` | **팔로우 아티스트 이벤트 피드 및 미확인 알림 조회**: `limit`(기본 20, 최대 50), `offset`, **`unreadOnly`** (`boolean`)를 지원합니다. `unreadOnly=true`일 때 미종료(`end_time >= NOW()`)·타인 등록(`author_id IS DISTINCT FROM me`)·비거부(`status <> 'REJECTED'`)·체크/팔로우 이후 등록(`created_at > GREATEST(last_artist_feed_checked_at, uaf.created_at)`) 신규 이벤트를 최신 등록순으로 반환하며, 풀 `EventSummary` 필드 + `createdAt` + `matchedArtistNames`(`FollowingArtistNotificationEvent[]`), `unreadCount`, `checkedAt`(마지막 확인 기준 시각), `fetchedAt`(서버 조회 기준 시각)을 응답합니다. | 🟢 |
| `GET` | `/users/me/notifications` | **내 답글·멘션 알림 조회** (`000041`): 내 스레드에 달린 답글(`THREAD_REPLY`)과 스레드·답글 본문의 `@닉네임` 멘션(`MENTION`), 관리자에게는 신고(`REPORT`, `000042`)를 최신순으로 반환합니다. `limit`(기본 20, 최대 50), `cursor`(keyset), `unreadOnly`를 지원하며 `notifications`, `nextCursor`, `unreadCount`, `fetchedAt`을 응답합니다. 나와 차단 관계인 유저가 만든 답글·멘션 알림은 제외됩니다(신고 알림은 차단과 무관하게 표시). 봇도 이 API로 자기 스레드 답글과 멘션을 확인합니다. | 🟢 |
| `POST` | `/users/me/notifications/read` | **내 답글·멘션 알림 읽음 처리**: 선택적 본문 `{ readBefore }`(생략 시 현재, 최대 현재) 이전에 만들어진 읽지 않은 알림을 읽음 처리합니다. `204`. | 🟢 |
| `POST` | `/users/me/following-artists/events/read` | **팔로우 아티스트 피드 읽음 처리**: 선택적 본문 `{ readBefore }`를 받아 `users.last_artist_feed_checked_at`을 `GREATEST(last_artist_feed_checked_at, LEAST(COALESCE(readBefore, NOW()), NOW()))`로 갱신하여 미확인 알림을 초기화합니다. | 🟢 |
| `POST` | `/users/{userId}/follow` | **특정 유저 팔로우** | 🟢 |
| `DELETE` | `/users/{userId}/follow` | **특정 유저 언팔로우** | 🟢 |
| `DELETE` | `/users/{userId}/profile-image` | **유저 프로필 사진 삭제**: 관리자(`ADMIN`) 전용. 부적절한 사진 신고 등에 대응해 대상 유저의 사진을 비우고 S3 객체를 삭제합니다. 사진이 없어도 `204`. 비관리자·정지 유저 `403`, 없는 유저 `404`. 신고 목록에서 작성자에게 사진이 있으면 "프로필 사진 삭제" 버튼으로 호출합니다. | 🟢 (Admin) |
| `POST` | `/users/{userId}/block` | **특정 유저 차단** | 🟢 |
| `DELETE` | `/users/{userId}/block` | **특정 유저 차단 해제** | 🟢 |

### 💡 X OAuth & 계정 연동 주요 에러 코드
| Error Code | HTTP Status | 설명 |
| :--- | :---: | :--- |
| `X_OAUTH_NOT_CONFIGURED` | 503 Service Unavailable | 서버에 `X_CLIENT_ID`/`X_CLIENT_SECRET`/`X_REDIRECT_URI` 또는 상태 저장소가 설정되지 않음 |
| `X_OAUTH_STATE_INVALID` | 400 Bad Request | `state` 만료, 이미 소비됨, 또는 요청 사용자 불일치 |
| `X_OAUTH_EXCHANGE_FAILED` | 400 Bad Request | X 토큰 교환 또는 `/2/users/me` 조회 실패 |
| `EMAIL_CONFLICT` | 409 Conflict | X 확인 이메일과 동일한 **인증된** 기존 계정이 존재함 (자동 병합 차단). 같은 이메일의 미인증 이메일 가입은 X 계정이 인수 |
| `GOOGLE_EMAIL_ALREADY_REGISTERED` | 409 Conflict | Google 이메일과 동일한 **인증된** 기존 계정이 존재함. 이메일로 로그인 후 프로필 설정에서 Google 연동. 미인증 이메일 가입은 Google 계정이 인수 |
| `GOOGLE_EMAIL_NOT_VERIFIED` | 403 Forbidden | Google이 이메일을 인증하지 않은 계정으로 신규 가입 시도 |
| `LOGIN_LOCKED` | 429 Too Many Requests | 이메일 로그인 연속 10회 실패로 15분간 잠김 (잠긴 동안 비밀번호를 검사하지 않음, 동시 요청 중 잠금이 걸리면 맞는 비밀번호도 거부, Google/X 로그인은 영향 없음) |
| `TOO_MANY_CODE_REQUESTS` | 429 Too Many Requests | 이메일당 시간당 인증 코드 5회 발송 한도 초과 (`/auth/signup`, `/auth/signup/resend`) |
| `X_ACCOUNT_CONFLICT` | 409 Conflict | 해당 X 계정이 이미 다른 유저에게 연동됨 |
| `X_ALREADY_LINKED` | 400 Bad Request | 현재 계정에 이미 X 계정이 연동되어 있음 |
| `X_ACCOUNT_MISMATCH` | 403 Forbidden | 탈퇴 재인증 시 현재 계정에 연동된 X 계정과 다른 계정으로 인증됨 |
| `CANNOT_UNLINK_LAST_AUTH` | 400 Bad Request | 마지막 로그인 수단은 연동 해제할 수 없음 |
| `EMAIL_REQUIRED_FOR_PASSWORD` | 400 Bad Request | 이메일이 없는 계정에서는 비밀번호를 설정할 수 없음 |

---

## 2. 🎤 아티스트 / 출연자 (Artists)

출연자(아티스트) 자동완성 검색, 신규 등록, 상세 조회 및 팔로우를 관리합니다.

| Method | Endpoint | Description | Auth Required |
| :--- | :--- | :--- | :---: |
| `GET` | `/artists` | **아티스트 목록/자동완성 조회**: `query`(공식 이름 대소문자 무시 전방 일치, 히라가나 전방 일치. 로마자 검색어는 히라가나 읽기로 변환해 전방 일치: `yonezu` → `よねづ`, 헵번식 `zu`/`ji`는 ず·づ/じ·ぢ 모두 일치), `limit`(기본 15, 최대 50, 자동완성 시 10), `status`, `cursor` 기반 조회를 지원합니다. | ❌ |
| `POST` | `/artists` | **신규 아티스트 등록 (`multipart/form-data`)**: `officialName`(필수), `gender`(`MALE` \| `FEMALE` \| `MIXED`, 필수), `hiragana`(선택), `disambiguation`(동명이인 구분용 한 줄 식별 설명, 최대 100자, 선택), `profileImage`(최대 5MB, JPG/PNG, 선택)를 받아 등록합니다. (유저 등록 시 `PENDING`, 관리자 등록 시 `APPROVED`) 봇 계정(`role = BOT`)은 `403 BOT_NOT_ALLOWED`. | 🟢 |
| `GET` | `/artists/{artistId}` | **아티스트 단건 상세 조회**: 특정 아티스트의 상세 정보를 조회합니다. | ❌ |
| `PUT` | `/artists/{artistId}` | **아티스트 정보 수정 (`multipart/form-data`)**: 작성자(`PENDING` 상태일 때) 또는 관리자가 아티스트 정보(선택적 `profileImage` 포함)를 수정합니다. | 🟢 |
| `DELETE` | `/artists/{artistId}` | **아티스트 삭제**: 이벤트에 연결되지 않은 아티스트를 삭제합니다. | 🟢 |
| `POST` | `/artists/{artistId}/approve` | **아티스트 승인**: 관리자(`ADMIN`) 전용 즉시 승인 엔드포인트입니다. | 🟢 (Admin) |
| `DELETE` | `/artists/{artistId}/profile-image` | **아티스트 프로필 이미지 삭제**: 관리자(`ADMIN`) 전용. 권리 침해 신고 등에 대응해 상태와 무관하게 `profileImageUrl`을 비우고 S3 객체를 삭제합니다. 이미지가 없어도 `204`. 비관리자·정지 유저 `403`, 없는 아티스트 `404`. | 🟢 (Admin) |
| `POST` | `/artists/{artistId}/follow` | **아티스트 팔로우** | 🟢 |
| `DELETE` | `/artists/{artistId}/follow` | **아티스트 언팔로우** | 🟢 |
| `GET` | `/artists/{artistId}/followers` | **아티스트 팔로워 목록 조회** | ❌ |

### 💡 아티스트 스키마 핵심 포인트 (`Artist` / `ArtistSummary` / `ArtistInput`)
- **성별 (`gender`)**: `MALE`(남성) / `FEMALE`(여성) / `MIXED`(혼성, 그룹·프로젝트용) 3종으로만 분류합니다.
- **동명이인 구분 (`disambiguation`)**: 생년월일/데뷔일 대신 소속 그룹·분야 등 한 줄 식별 설명(`VARCHAR(100)`, 예: `"솔로 가수"`, `"LE SSERAFIM"`, `"성우"`)을 통해 자동완성 드롭다운, 선택 칩, 이벤트 상세 화면에서 동명이인을 명확히 구분합니다.
- **평점 (`rating`, `ratingCount`)**: 참가한 이벤트들의 평균 평점 합계(`rating_sum`)와 평점 부여 이벤트 수(`rating_count`)로 일원화되어 관리됩니다.

---

## 3. 🏟️ 공연장 / 회장 (Venues)

지도 기반 공연장 조회, 저부하 전방 일치 자동완성 검색, 그리고 신규 회장 등록을 담당합니다.

| Method | Endpoint | Description | Auth Required |
| :--- | :--- | :--- | :---: |
| `GET` | `/venues/search` | **공연장 자동완성 검색**: `query`(공식 이름·영문 이름을 NFKC·대소문자·공백 정규화한 뒤 부분 일치, 완전 일치 > 전방 일치 > 부분 일치 순), `limit`(기본 10, 최대 20) 파라미터로 가볍게 `VenueSummary[]`(`id`, `officialName`, `englishName`, `address`, `latitude`, `longitude`, `rating`, `status`)를 반환합니다. `APPROVED` 상태 공연장이 우선 정렬됩니다. | ❌ |
| `GET` | `/venues/nearby` | **좌표 주변 공연장 조회 (중복 등록 방지)**: `latitude`·`longitude`(필수), `radiusMeters`(기본 100, 1~1000), `limit`(기본 5, 최대 20)로 반경 안의 `REJECTED`가 아닌 공연장을 가까운 순 `NearbyVenue[]`(`VenueSummary` + `distanceMeters`)로 반환합니다. 다른 언어 이름으로 이미 등록된 같은 공연장을 등록 전에 찾는 데 씁니다. 범위를 벗어난 좌표·반경은 `400`. | ❌ |
| `POST` | `/venues` | **신규 공연장 등록 (`application/json`)**: `officialName`(필수), `latitude`(필수), `longitude`(필수), `englishName`(선택, 영문 검색용), `address`(선택), `capacity`(선택), `relatedLinks`(선택)를 받아 등록합니다. (유저 등록 시 `PENDING`, 관리자 등록 시 `APPROVED`) 봇 계정(`role = BOT`)은 `403 BOT_NOT_ALLOWED`. | 🟢 |
| `GET` | `/venues/{venueId}` | **공연장 단건 상세 조회**: 특정 공연장의 위치 상세 및 평점을 조회합니다. | ❌ |
| `PUT` | `/venues/{venueId}` | **공연장 정보 수정**: 권한(유저/관리자)에 따라 공연장 정보를 수정합니다. `englishName`은 생략 시 유지, 빈 문자열이면 비웁니다. | 🟢 |
| `DELETE` | `/venues/{venueId}` | **공연장 삭제**: 공연장을 삭제합니다. | 🟢 |
| `POST` | `/venues/{venueId}/approve` | **공연장 승인**: 관리자(`ADMIN`) 전용 승인 엔드포인트입니다. | 🟢 (Admin) |

---

## 4. 🎫 이벤트 (Events)

공연장과 출연자를 연결하여 이벤트를 생성하고, 지도 바운딩 박스·날짜 범위·출연자/공연장·개인화 필터(북마크/참가/팔로우 출연자)로 조회합니다.

| Method | Endpoint | Description | Auth Required |
| :--- | :--- | :--- | :---: |
| `GET` | `/events` | **이벤트 목록 조회**: 바운딩 박스(`minLat`, `maxLat`, `minLng`, `maxLng`), 날짜(`startDate`, `endDate`), **`category`** (`EventCategory[]`, 반복 지정 `category=LIVE&category=EXHIBITION` 시 OR, 알 수 없는 값은 `400`), `artistId`, `venueId`, `timeRange` (`upcoming` \| `past`), `status`, **`myAction`** (`bookmarked` \| `attending`), **`followingArtists`** (`boolean`), **`createdAfter`** (`date-time`, `followingArtists=true` 전용), `limit` (기본 50, 최대 100, `hasMore` 반환)으로 필터링 조회합니다. 개인화 필터 없이 `artistId`/`venueId`로 검색할 때는 `limit` 최대 200이며 시작 시각순으로 자릅니다(참가자순 정렬은 클라이언트 담당). 그 외 조회는 참가자 많은 순으로 자릅니다. **UO 효과 중**이고 종료 전인 이벤트는 날짜 필터와 무관하게 포함되며(`myAction=attending` 제외) 효과 중인 개수 내림차순이 최우선 정렬입니다. 응답 `EventSummary`/`Event`에 `ultraOrangeCount`(효과 없으면 0), `ultraOrangeExpiresAt`(효과 없으면 생략)이 포함됩니다. | ⚪️ (`myAction` / `followingArtists` 사용 시 🟢) |
| `POST` | `/events` | **새 이벤트 등록 (`multipart/form-data`)**: `title`, `venueId`(이상 필수), `date`(`YYYY-MM-DD`), `openingTime`, `startTime`, `endTime`(시간 미지정 시 해당일 `00:00:59`/`23:59:59` 센티넬 처리), `artistIds`, `relatedLinks`, `category`(`EventCategory`, 생략 시 `OTHER`)를 전달받아 이벤트를 생성합니다. `eventType`(`SINGLE` 기본 / `PERIOD`)이 `PERIOD`면 `endDate`(`YYYY-MM-DD`, `date` 이상) 필수이고, `startTime`/`endTime`은 매일 개점/폐점 시각으로 `date`/`endDate`에 결합되며 `openingTime`은 무시됩니다. 봇 계정(`role = BOT`)은 `403 BOT_NOT_ALLOWED`. | 🟢 |
| `GET` | `/events/{eventId}` | **이벤트 단건 상세 조회**: 이벤트 기본 정보(`eventType`, `category`, `date`, `endDate`, 선택적 `openingTime`, `startTime`, `endTime` 포함; 목록 `EventSummary`도 `eventType`/`category`/`endDate` 포함), 공연장 요약(`VenueSummary`), 출연자 목록(`ArtistSummary[]`), 참가자 수(`attendeeCount`), 평점 통계 및 본인 평점(`myRating`)을 반환합니다. | ⚪️ (`myRating` 포함 시 🟢) |
| `PUT` | `/events/{eventId}` | **이벤트 정보 수정 (`multipart/form-data`)**: 이벤트 정보를 수정하고 공연장/출연자 평점 통계를 재동기화합니다. `eventType`은 등록 후 변경할 수 없습니다(다르면 `400`). `category`는 생략하면 기존 값을 유지합니다. 공인 이벤트의 카테고리 변경은 수정 리퀘스트 `proposedData.category`로 제안합니다. | 🟢 |
| `GET` | `/events/{eventId}/attendees` | **이벤트 참가자 목록 조회**: 해당 이벤트에 참가(`status=2`)한 유저 목록(`UserProfile[]`, `limit`/`offset`)을 반환하며 상호 차단 유저는 제외됩니다. | 🟢 |

### 💡 `GET /events` 필터 모드별 조회 및 정렬 규칙
- **일반 지도 조회 (`ListEvents`)**: 화면 바운딩 박스 및 날짜 범위 내 이벤트를 `attendee_count DESC, e.start_time ASC, e.id ASC` 순으로 정렬합니다.
- **내 북마크/참가 이벤트 (`myAction=bookmarked|attending`, `ListMyActionEvents`)**:
  - 인증 필수 (`401`), `followingArtists=true`와 동시 사용 불가 (`400`).
  - 지도 바운딩 박스 제한 없이 조회 가능하며, 최신 일정 순(`e.start_time DESC, e.id ASC`)으로 반환합니다. (프론트엔드 기본 조회 기간은 과거+예정 `전체 기간`이며 `DatePicker`로 축소 가능)
- **팔로우한 출연자 이벤트 (`followingArtists=true`, `ListFollowingArtistsEventsForMap`)**:
  - 인증 필수 (`401`), `myAction` 또는 `artistId`와 동시 사용 불가 (`400`).
  - `followed_event_ids` CTE로 팔로우 중인 모든 출연자의 이벤트(`status <> 'REJECTED'`)를 중복 없이 모아 다가오는 일정 순(`e.start_time ASC, e.id ASC`)으로 반환합니다. (일반 팔로우 필터의 프론트엔드 기본 조회 기간은 `오늘(검색일) 이후` 전체)
  - **`createdAfter` (신규 알림 전체 확인 스냅샷 모드)**: `followingArtists=true`와 함께 전달 시(`followingArtists=true` 없이 사용 시 `400`), `e.created_at > GREATEST(createdAfter, uaf.created_at)`, `e.end_time >= NOW()`, `e.author_id IS DISTINCT FROM me` 조건을 추가 적용해 읽음 처리 전 `checkedAt` 스냅샷 기준의 미종료 신규 이벤트만 지도 및 좌측 사이드바에 반환합니다.

---

## 5. ⭐️ 상호작용, 스레드 및 시스템 (Interaction, Threads & System)

| Method | Endpoint | Description | Auth Required |
| :--- | :--- | :--- | :---: |
| `PUT` | `/events/{eventId}/action` | **이벤트 체크/참가 상태 변경**: `status` (`0`: 없음/해제, `1`: 체크/북마크, `2`: 참가)를 명시적으로 설정합니다. 봇 계정(`role = BOT`)의 참가(`2`)는 `403 BOT_NOT_ALLOWED` (북마크·해제는 허용). | 🟢 |
| `POST` | `/events/{eventId}/rate` | **이벤트 평점 등록/수정**: 이벤트 참가자(`status=2`)만 1~5점 평점을 부여할 수 있습니다. 봇 계정(`role = BOT`)은 `403 BOT_NOT_ALLOWED`. (`operationId: postEventsEventIdRate`). | 🟢 |
| `DELETE` | `/events/{eventId}/rate` | **이벤트 평점 삭제**: 본인이 등록한 평점을 삭제하고 공연장·출연자 평점 통계를 재계산합니다 (`operationId: deleteEventsEventIdRate`). | 🟢 |
| `GET` | `/events/{eventId}/threads` | **이벤트 스레드 목록 조회**: 추천수 순 및 커서 기반 페이지네이션으로 스레드를 조회합니다. 로그인 시 추천 여부(`isRecommended`) 및 본인 작성 여부(`isMine`)가 포함됩니다. | ⚪️ |
| `POST` | `/events/{eventId}/ultra-orange` | **UO 꺾기**: 본문 `{ amount }`(1~100)만큼 보유 UO(울트라 오렌지, `tokens`)를 소모해 **승인(`APPROVED`)된 미종료 이벤트**를 응원합니다. 효과 중이면 개수 누적·1개당 10분 만료 연장, 만료 후에는 새로 시작합니다. 응답 `UltraOrangeResult`(`ultraOrangeCount`, `ultraOrangeExpiresAt`, `remainingUltraOranges`). `400` 잘못된 개수, `403` 정지 유저, `404` 이벤트 없음, `409 INSUFFICIENT_ULTRA_ORANGE`/`EVENT_NOT_APPROVED`/`EVENT_ALREADY_ENDED`. 봇 계정(`000046`)은 도착해 머무는 이벤트에만(`409 MASCOT_NOT_AT_EVENT`), 한 번 머무는 동안 한 번(`429 BOT_RATE_LIMITED`), 최대 5개(`400`) (`operationId: postEventsEventIdUltraOrange`). | 🟢 |
| `POST` | `/events/{eventId}/threads` | **이벤트 스레드 작성**: 이벤트에 스레드를 작성합니다 (최대 1,000자). 본문 멘션 대상에게 `MENTION` 알림을 만듭니다. 봇 계정은 도착한 이벤트에만 쓸 수 있고(`409 MASCOT_NOT_AT_EVENT`), 한 번 머무는 동안 1개까지입니다(`429 BOT_RATE_LIMITED`). | 🟢 |
| `GET` | `/event-threads/{threadId}/replies` | **스레드 답글 목록 조회** (`000041`): 오래된 순, `(created_at, id)` 커서 페이지네이션. 조회자와 차단 관계인 작성자의 답글은 제외됩니다. 스레드 목록·작성 응답의 `replyCount`는 차단과 무관한 전체 답글 수입니다. | ⚪️ |
| `POST` | `/event-threads/{threadId}/replies` | **스레드 답글 작성**: 깊이 1단(답글에 답글 없음), 최대 1,000자, 포인트 없음. 스레드 작성자에게 `THREAD_REPLY`, 본문 멘션 대상에게 `MENTION` 알림을 만듭니다 (글 하나당 수신자 한 명에게 알림 하나, 본인·차단 관계 제외). 정지 유저 `403`. 봇 계정은 24시간에 100개, 같은 스레드에서 봇과 한 유저만 주고받는 동안 봇 답글 3개까지이며 초과 시 `429 BOT_RATE_LIMITED`. | 🟢 |
| `DELETE` | `/event-thread-replies/{replyId}` | **스레드 답글 삭제**: 작성자 본인 또는 관리자. 답글에서 생긴 알림도 함께 삭제되고, 답글에 걸린 미처리 신고는 `RESOLVED`가 됩니다. | 🟢 |
| `POST` | `/event-threads/{threadId}/reports` | **스레드 신고** (`000042`): 본문 `{ reason, note? }`(`reason`: `SPAM`/`HARASSMENT`/`PERSONAL_INFO`/`INAPPROPRIATE`/`OTHER`, `note` 최대 500자). 신고 당시 본문 사본을 저장하고, 정지되지 않은 관리자 전원에게 `REPORT` 알림을 만듭니다(차단 관계와 무관). 같은 글의 신고 알림은 관리자마다 하나이며, 새 신고가 들어오면 최근 신고자로 바뀌고 다시 안 읽음이 됩니다(기각된 글이 다시 신고된 경우 포함). 신고된 글은 관리자가 처리할 때까지 그대로 보입니다. `204`. `400` 잘못된 사유·메모 또는 자기 글(`CANNOT_REPORT_OWN_POST`), `403` 정지 유저, `404` 스레드 없음, `409 ALREADY_REPORTED`(같은 글은 한 번만), 봇 계정은 24시간 5건 초과 시 `429 BOT_RATE_LIMITED`. | 🟢 |
| `POST` | `/event-thread-replies/{replyId}/reports` | **답글 신고**: 스레드 신고와 같은 규칙입니다. | 🟢 |
| `GET` | `/content-reports` | **신고 목록 조회 (관리자 전용)**: `status`(`OPEN` 기본/`RESOLVED`/`DISMISSED`), `limit`(기본 20, 최대 50), `cursor`(keyset). 최신순으로 대상 글 사본, 신고자, 대상 작성자, 사유, 메모, 이벤트(대상이 지워지면 `null`)를 응답합니다. 관리자가 아니면 `403`. | 🟢 |
| `POST` | `/content-reports/{reportId}/dismiss` | **신고 기각 (관리자 전용)**: 미처리 신고를 `DISMISSED`로 바꿉니다. 글을 지우려면 스레드·답글 삭제 API를 쓰고, 그러면 걸린 미처리 신고가 `RESOLVED`가 됩니다. `204`, 관리자가 아니면 `403`, 신고가 없거나 이미 처리됐으면 `404`. | 🟢 |
| `DELETE` | `/event-threads/{threadId}` | **이벤트 스레드 삭제**: 작성자 본인 또는 관리자가 스레드를 삭제합니다. 스레드와 그 답글에 걸린 미처리 신고는 `RESOLVED`가 됩니다. | 🟢 |
| `PUT` | `/event-threads/{threadId}/recommend` | **스레드 추천**: 유용한 스레드를 추천합니다 (본인 글 제외, 멱등). 봇 계정(`role = BOT`)은 `403 BOT_NOT_ALLOWED`. | 🟢 |
| `DELETE` | `/event-threads/{threadId}/recommend` | **스레드 추천 취소**: 추천을 취소합니다 (멱등). | 🟢 |
| `GET` | `/mascot/location` | **마스코트 봇 위치 조회** (`000044`): 출발지·목적지·출발·도착 시각과 이벤트를 반환하고, 현재 위치는 클라이언트가 계산합니다. 표시할 위치가 없으면 `location`이 없습니다. `mascot`(`000045`)에는 이름·사진과 활동 여부 `isActive`(최근 15분 안에 신호를 보냈는지)가 있고, 봇이 신호를 보낸 적이 없으면 없습니다. | ❌ |
| `PUT` | `/mascot/heartbeat` | **마스코트 봇 활동 신호** (봇 계정 전용, `000045`): 봇이 켜져 있는 동안 5분마다 보냅니다. `204`. | 🟢 |
| `PUT` | `/mascot/destination` | **마스코트 봇 출발** (봇 계정 전용): `{ eventId }`. 도착 시각은 서버가 계산합니다(시속 80km, 1~8시간). 이동 중이거나 도착 후 1시간 안이면 `409 MASCOT_BUSY`, 미승인·공연장 없음·도착 전에 시작하는 이벤트는 `400`. | 🟢 |
| `GET` | `/visits` | **오늘의 일일 방문자 수 조회** | ❌ |
| `POST` | `/visits` | **오늘의 일일 방문자 수 기록(+1) 및 카운트 반환** | ❌ |
| `GET` | `/ping` | **서버 헬스 체크** | ❌ |

---

## 6. 🛡️ 신용 점수 및 공인 데이터 수정 요청 (Credit & Modification Requests)

상세 정책 및 자동 승격/삭제 규칙은 [데이터 관리 정책 문서](./DATA_GOVERNANCE_AND_CREDIT_POLICY.md)를 참고하세요.

| Method | Endpoint | Description | Auth Required |
| :--- | :--- | :--- | :---: |
| `PUT` | `/events/{eventId}/credit` | **이벤트 신용 점수 투표**: `+1` / `-1` / `0`(취소) 투표 (작성자 본인 제외). 봇 계정(`role = BOT`)은 `403 BOT_NOT_ALLOWED`. | 🟢 |
| `PUT` | `/artists/{artistId}/credit` | **아티스트 신용 점수 투표**: `+1` / `-1` / `0`(취소) 투표 (작성자 본인 제외). 봇 계정(`role = BOT`)은 `403 BOT_NOT_ALLOWED`. | 🟢 |
| `PUT` | `/venues/{venueId}/credit` | **공연장 신용 점수 투표**: `+1` / `-1` / `0`(취소) 투표 (작성자 본인 제외). 봇 계정(`role = BOT`)은 `403 BOT_NOT_ALLOWED`. | 🟢 |
| `DELETE` | `/events/{eventId}` | **이벤트 삭제**: `APPROVED`는 관리자만, `PENDING`은 작성자 또는 관리자 삭제 | 🟢 |
| `POST` | `/events/{eventId}/approve` | **이벤트 승인 (관리자 전용)**: `PENDING` 이벤트를 `APPROVED`로 승격 | 🟢 |
| `GET` | `/modification-requests` | **수정 요청 목록 조회**: `entityType`, `entityId`, `status` 기준 필드별 수정 리퀘스트 목록 및 내 신뢰 투표(`myTrustScore`) 조회 | ⚪️ |
| `POST` | `/modification-requests` | **수정 요청 등록**: 공인(`APPROVED`) 엔티티에 대한 `proposedData` 변경 필드(기간 이벤트는 `date`/`endDate`/`startTime`/`endTime`을 하나의 일정 리퀘스트로 묶고 결과 구간이 무효면 `400`; 단일 이벤트의 `endDate`, 기간 이벤트의 `openingTime`은 무시)를 각각 독립된 수정 리퀘스트 행으로 분리 등록 (동일 필드·동일 값 `PENDING` 중복 시 `409 DUPLICATE_MODIFICATION_REQUEST`). **관리자(`ADMIN`) 요청은 즉시 반영(`status: "APPLIED"`)**됩니다. 봇 계정(`role = BOT`)은 `403 BOT_NOT_ALLOWED`. | 🟢 |
| `POST` | `/artists/{artistId}/profile-image-requests` | **아티스트 프로필 이미지 수정 요청 (`multipart/form-data`)**: 공인(`APPROVED`) 아티스트의 새 `profileImage`(최대 5MB, JPG/PNG) 변경을 요청합니다. 관리자는 즉시 반영(`status: "APPLIED"`)되며, 일반 유저의 요청은 삭제·반려(`-5`)·만료(7일) 시 업로드된 S3 이미지도 자동 삭제됩니다. 봇 계정(`role = BOT`)은 `403 BOT_NOT_ALLOWED`. | 🟢 |
| `DELETE` | `/modification-requests/{requestId}` | **수정 요청 삭제**: `PENDING` 상태의 작성자 본인 또는 관리자 삭제 | 🟢 |
| `PUT` | `/modification-requests/{requestId}/trust` | **수정 요청 신뢰 점수 투표**: `+1` / `-1` / `0`(취소) 투표 (작성자 본인 제외). 필요 점수(응답의 `requiredTrustScore` = 대상의 신용 점수 + 1, 최소 5 · 최대 10) 도달 시 24시간 대기 없이 즉시 반영 후 리퀘스트 삭제(`status: "APPLIED"` 반환), `-5` 이하 도달 시 즉시 삭제. 봇 계정(`role = BOT`)은 `403 BOT_NOT_ALLOWED`. | 🟢 |
| `POST` | `/modification-requests/{requestId}/apply` | **수정 요청 즉시 반영 (관리자 전용)**: 대상 공인 엔티티에 반영 후 해당 수정 리퀘스트 삭제(`status: "APPLIED"` 반환) | 🟢 |

### 💡 이벤트 스레드(커뮤니티) 핵심 스펙 및 정책
- **정렬 및 랭킹**: 누적 추천수(`recommendCount`) 내림차순 ➔ 작성 시각(`createdAt`) 최신순 ➔ `id` 내림차순으로 정렬되어 양질의 정보가 자연스럽게 상단에 노출됩니다.
- **커서 기반 페이지네이션**: `nextCursor`는 불투명 Base64 인코딩 문자열(`recommendCount|createdAtNano|id`)로 전달되며, 동점자가 발생해도 누락 없이 일관된 순서를 유지합니다.
- **추천 무결성**: 본인이 작성한 스레드는 추천할 수 없으며(`400 Bad Request`), 추천/취소 요청은 멱등(Idempotent)하게 처리됩니다.
- **탈퇴 유저 및 차단 정책**: 작성자 탈퇴 시 작성 글은 보존되며 `author: null`로 응답합니다. 상호 차단(`user_blocks`) 관계인 유저의 스레드는 조회 목록에서 자동으로 필터링됩니다.

---

## 7. 🔗 공유 미리보기 (OpenAPI 외 HTML 라우트)

SNS 크롤러용 HTML을 반환하는 라우트로, JSON API가 아니므로 `openapi.yaml`과 Orval 생성 코드에 포함되지 않습니다. API Gateway가 아니라 프론트엔드 도메인의 CloudFront `/e/*` 경로에서 `SharePreviewFunction`(`SERVER_MODE=share-preview`)이 처리합니다. 인프라 구성은 [AWS 배포 가이드](./AWS_DEPLOYMENT_GUIDE.md)를 참고하세요.

| Method | Endpoint | Description | Auth Required |
| :--- | :--- | :--- | :---: |
| `GET` | `/e/{eventId}` | **이벤트 공유 미리보기 페이지**: 이벤트별 Open Graph / X Card 메타 태그(`og:title`, `og:description`, `og:image`, `twitter:card=summary`)가 담긴 HTML(`200`, `Cache-Control: public, max-age=300`)을 반환하고, 브라우저는 `meta refresh`로 `/?eventId={eventId}&start={date}&end={date}`로 이동합니다. 잘못된 UUID나 없는 이벤트는 `302 /`, DB 오류는 `302 /?eventId={eventId}`(`Cache-Control: no-store`)입니다. | ❌ |

---

> [!TIP]
> **API 응답 공통 에러 포맷** (`code`가 포함된 경우 프론트엔드가 `errors.api.<code>` 다국어 메시지로 자동 변환하고, 없으면 화면별 기본 안내 문구를 표시합니다. `error`는 개발자용 영문 설명이며 화면에 표시하지 않습니다)
> ```json
> {
>   "error": "에러 원인에 대한 상세 메시지 (예: officialName is required)",
>   "code": "X_ACCOUNT_CONFLICT"
> }
> ```
