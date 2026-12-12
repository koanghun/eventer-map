# 🗂️ 데이터베이스 테이블 스키마 명세 및 활용 현황 분석

[⬅️ 홈으로 돌아가기](./Home.md) | [관련 문서: DB 마이그레이션 가이드](./DATABASE_MIGRATION_GUIDE.md) | [관련 문서: sqlc 가이드](./SQLC_GUIDE.md)

이 문서는 `backend/db/migration/`(`000001` ~ `000046`)과 `backend/db/query/*.sql`을 기반으로 Eventer Map의 **PostgreSQL 전체 테이블 스키마(25개 테이블)**를 정의하고, 정리된 요소 및 인덱스 최적화 내역을 정리한 기술 위키입니다.

---

## 1. 📐 전체 ERD (Entity-Relationship Diagram)

```mermaid
erDiagram
    users ||--o{ artists : "author_id (SET NULL)"
    users ||--o{ venues : "author_id (SET NULL)"
    users ||--o{ events : "author_id (SET NULL)"
    users ||--o{ event_threads : "author_id (SET NULL)"

    venues ||--o{ events : "venue_id (SET NULL)"
    events ||--o{ event_artists : "CASCADE"
    artists ||--o{ event_artists : "CASCADE"

    users ||--o{ event_user_actions : "CASCADE"
    events ||--o{ event_user_actions : "CASCADE"

    users ||--o{ user_event_ratings : "CASCADE"
    events ||--o{ user_event_ratings : "CASCADE"

    users ||--o{ user_follows : "follower_id / followee_id (CASCADE)"
    users ||--o{ user_blocks : "blocker_id / blocked_id (CASCADE)"
    users ||--o{ user_artist_follows : "CASCADE"
    artists ||--o{ user_artist_follows : "CASCADE"

    events ||--o{ event_threads : "CASCADE"
    users ||--o{ thread_recommendations : "CASCADE"
    event_threads ||--o{ thread_recommendations : "CASCADE"
    event_threads ||--o{ event_thread_replies : "CASCADE"
    users ||--o{ event_thread_replies : "author_id (SET NULL)"
    users ||--o{ user_notifications : "recipient_id (CASCADE) / actor_id (SET NULL)"
    event_threads ||--o{ user_notifications : "CASCADE"
    event_thread_replies ||--o{ user_notifications : "CASCADE"
    users ||--o{ content_reports : "reporter_id / target_author_id / resolved_by (SET NULL)"
    users ||--o| mascot_locations : "user_id (CASCADE)"
    users ||--o| mascot_heartbeats : "user_id (CASCADE)"
    events ||--o{ mascot_locations : "SET NULL"
    event_threads ||--o{ content_reports : "SET NULL"
    event_thread_replies ||--o{ content_reports : "SET NULL"

    users ||--o{ event_credit_votes : "CASCADE"
    events ||--o{ event_credit_votes : "CASCADE"
    users ||--o{ artist_credit_votes : "CASCADE"
    artists ||--o{ artist_credit_votes : "CASCADE"
    users ||--o{ venue_credit_votes : "CASCADE"
    venues ||--o{ venue_credit_votes : "CASCADE"

    users ||--o{ modification_requests : "author_id (SET NULL)"
    users ||--o{ modification_request_votes : "CASCADE"
    modification_requests ||--o{ modification_request_votes : "CASCADE"

    users {
        UUID id PK
        VARCHAR email UK
        VARCHAR display_name UK
        VARCHAR password_hash
        VARCHAR google_id UK
        VARCHAR x_id UK
        VARCHAR x_username
        TEXT profile_image_url
        BOOLEAN is_banned
        BOOLEAN is_email_verified
        VARCHAR role
        INTEGER token_version
        INTEGER failed_login_attempts
        TIMESTAMPTZ login_locked_until
        TIMESTAMPTZ last_artist_feed_checked_at
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }

    artists {
        UUID id PK
        VARCHAR official_name
        VARCHAR hiragana
        VARCHAR_100 disambiguation
        VARCHAR gender
        VARCHAR profile_image_url
        DOUBLE rating_sum
        INTEGER rating_count
        VARCHAR status
        UUID author_id FK
        INTEGER credit_score
        INTEGER credit_count
        TIMESTAMPTZ high_credit_since
        TIMESTAMPTZ low_credit_since
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }

    venues {
        UUID id PK
        VARCHAR official_name
        VARCHAR english_name
        VARCHAR address
        DOUBLE latitude
        DOUBLE longitude
        TEXT_ARRAY related_links
        INTEGER capacity
        DOUBLE rating_sum
        INTEGER rating_count
        VARCHAR status
        UUID author_id FK
        INTEGER credit_score
        INTEGER credit_count
        TIMESTAMPTZ high_credit_since
        TIMESTAMPTZ low_credit_since
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }

    events {
        UUID id PK
        VARCHAR title
        UUID venue_id FK
        TIMESTAMPTZ opening_time
        TIMESTAMPTZ start_time
        TIMESTAMPTZ end_time
        TEXT_ARRAY related_links
        DOUBLE rating_sum
        INTEGER rating_count
        VARCHAR status
        UUID author_id FK
        INTEGER credit_score
        INTEGER credit_count
        TIMESTAMPTZ high_credit_since
        TIMESTAMPTZ low_credit_since
        INTEGER ultra_orange_count
        TIMESTAMPTZ ultra_orange_expires_at
        VARCHAR event_type
        VARCHAR category
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
```

---

## 2. 🗃️ 도메인별 테이블 상세 명세 (총 25개 테이블)

### 2.1. 회원 및 인증 도메인 (`users`, `verification_tokens`)

#### 1) `users` — 사용자 계정
| 컬럼명 | 데이터 타입 | 제약 조건 | 기본값 | 설명 |
| :--- | :--- | :--- | :--- | :--- |
| `id` | `UUID` | `PRIMARY KEY` | `uuid_generate_v4()` | 사용자 고유 식별자 |
| `email` | `VARCHAR` | `UNIQUE`, `NULL`, `CHECK (email = lower(trim(email)))` (`000031`) | - | 이메일 주소 (이메일 없는 X OAuth 가입 시 `NULL` 허용; 다중 `NULL` 가능). 항상 공백 제거·소문자로 저장(`service.normalizeEmail`)하므로 조회는 대소문자를 구분하지 않음 |
| `display_name` | `VARCHAR` | `NOT NULL`, `UNIQUE` (`000002`) | - | 사용자 닉네임 |
| `password_hash` | `VARCHAR` | `NULL` | - | bcrypt 해시 비밀번호 (소셜 전용 가입 시 `NULL`) |
| `google_id` | `VARCHAR` | `UNIQUE`, `NULL` | - | Google OAuth `sub` 식별자 |
| `x_id` | `VARCHAR` | `UNIQUE`, `NULL` (`000018`) | - | X(Twitter) OAuth `user.id` 불변 식별자 |
| `x_username` | `VARCHAR` | `NULL` (`000018`) | - | 연동된 X `@username` 핸들 (표시 및 동기화용) |
| `profile_image_url` | `TEXT` | `NULL` (`000043`) | - | 프로필 사진 URL (`users/profiles/<uuid>.jpg`, 256px JPEG로 재인코딩). 교체·삭제·탈퇴·관리자 삭제 시 이전 S3 객체도 삭제 |
| `is_banned` | `BOOLEAN` | `NOT NULL` | `false` | 계정 정지(Ban) 여부 |
| `is_email_verified` | `BOOLEAN` | `NOT NULL` (`000003`) | `false` | 이메일 인증 완료 여부 |
| `last_artist_feed_checked_at` | `TIMESTAMPTZ` | `NOT NULL` (`000006`, `000020`) | `NOW()` | 팔로우 아티스트 피드 마지막 확인 시각 (`000020`에서 기본값을 `'1970-01-01'` ➔ `NOW()`로 변경 및 기존 미체크 행 보정; `CountUnreadFollowingArtistEvents`, `ListFollowingArtistEvents`, `GetLastArtistFeedCheckedAt`, `UpdateLastArtistFeedCheckedAt`에 사용) |
| `role` | `VARCHAR` | `NOT NULL` (`000008`) | `'USER'` | 권한 (`USER`, `ADMIN`, `BOT`). `BOT`은 AI 마스코트 계정으로 일반 유저처럼 작성하되 투표·참가 표시·평점·추천은 차단 |
| `experience` | `INTEGER` | `NOT NULL`, `CHECK (>= 0)` (`000023`) | `0` | 누적 경험치 (소모 불가, 레벨 산정 기준) |
| `tokens` | `INTEGER` | `NOT NULL` (`000023`, `000026`에서 `CHECK (>= 0)` 제거) | `0` | 보유 UO(울트라 오렌지, 소모 가능). 이미 소모한 양을 회수하면 음수(빚)가 될 수 있으며 API·화면에도 음수 그대로 표시 |
| `token_version` | `INTEGER` | `NOT NULL` (`000028`) | `0` | Refresh Token의 `tv` 클레임과 비교하는 세션 버전. 로그아웃·비밀번호 변경 시 `+1`되어 해당 유저의 모든 Refresh Token이 무효화됨 (`tv`가 없는 기존 토큰은 `0`으로 간주) |
| `failed_login_attempts` | `INTEGER` | `NOT NULL` (`000030`) | `0` | 이메일 로그인 연속 실패 횟수. 10회째 실패 시 `0`으로 되돌리고 `login_locked_until`을 설정, 성공 시 초기화 |
| `login_locked_until` | `TIMESTAMPTZ` | `NULL` (`000030`) | - | 이 시각까지 비밀번호 로그인 거부 (`429 LOGIN_LOCKED`, 15분) |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL` | `NOW()` | 가입 시각 |
| `updated_at` | `TIMESTAMPTZ` | `NOT NULL` | `NOW()` | 프로필/비밀번호 수정 시각 |

#### 2) `verification_tokens` — 이메일 회원가입 인증 코드 (`000003`)
| 컬럼명 | 데이터 타입 | 제약 조건 | 기본값 | 설명 |
| :--- | :--- | :--- | :--- | :--- |
| `email` | `VARCHAR` | `PRIMARY KEY`, `CHECK (email = lower(trim(email)))` (`000031`) | - | 인증 대상 이메일 (공백 제거·소문자) |
| `code` | `VARCHAR(6)` | `NOT NULL` | - | 6자리 인증 번호 |
| `expires_at` | `TIMESTAMPTZ` | `NOT NULL` | - | 만료 시각 (발급 후 5분) |
| `attempts` | `INT` | `NOT NULL` (`000017`) | `0` | 현재 코드의 검증 실패 횟수 (최대 5회, 새 코드 발급 시 초기화) |
| `send_count` | `INTEGER` | `NOT NULL` (`000030`) | `1` | `send_window_started_at`부터 1시간 동안 발송한 코드 수 (최대 5회, `429 TOO_MANY_CODE_REQUESTS`) |
| `send_window_started_at` | `TIMESTAMPTZ` | `NOT NULL` (`000030`) | `NOW()` | 발송 한도 1시간 창의 시작 시각 (창이 지나면 다음 발송 때 재시작) |

#### `refresh_tokens` (`000032`)
발급된 Refresh Token(`jti`)마다 한 행. 갱신 때 1회용으로 소비되며, 30초 유예 뒤 재사용되면 탈취로 보고 유저의 `token_version`을 올립니다.

| 컬럼명 | 데이터 타입 | 제약 조건 | 기본값 | 설명 |
| :--- | :--- | :--- | :--- | :--- |
| `id` | `UUID` | `PRIMARY KEY` | - | Refresh Token의 `jti` 클레임 |
| `user_id` | `UUID` | `NOT NULL`, `FK → users(id) ON DELETE CASCADE` | - | 토큰 소유자 (탈퇴 시 함께 삭제) |
| `expires_at` | `TIMESTAMPTZ` | `NOT NULL` | - | 토큰 만료 시각 (발급 후 7일). 지난 행은 같은 유저의 다음 발급 때 삭제 |
| `used_at` | `TIMESTAMPTZ` | `NULL` | - | 처음 갱신에 쓰인 시각 (`NULL` = 미사용) |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL` | `NOW()` | 발급 시각 |

인덱스: `idx_refresh_tokens_user_id_expires_at (user_id, expires_at)`

---

### 2.2. 핵심 도메인 (`artists`, `venues`, `events`, `event_artists`)

#### 3) `artists` — 출연자(아티스트) 정보
> `000013`~`000015`를 통해 `birth_date`, `debut_date` 및 초기 신용점수가 제거되고 `disambiguation` 및 이벤트 평균 평점 캐시(`rating_sum`, `rating_count`)로 일원화되었으며, 이후 `000021`에서 지속 시간 기반 신용 점수 시스템(`credit_score`, `credit_count`, `high_credit_since`, `low_credit_since`)이 재도입되었습니다.

| 컬럼명 | 데이터 타입 | 제약 조건 | 기본값 | 설명 |
| :--- | :--- | :--- | :--- | :--- |
| `id` | `UUID` | `PRIMARY KEY` | `uuid_generate_v4()` | 아티스트 고유 식별자 |
| `official_name` | `VARCHAR` | `NOT NULL` | - | 공식 표기명 |
| `hiragana` | `VARCHAR` | `NULL` | - | 히라가나 읽는 법 (자동완성 검색 지원) |
| `disambiguation` | `VARCHAR(100)` | `NULL` (`000014`) | - | 동명이인 구분용 한 줄 설명 (소속, 분야 등) |
| `gender` | `VARCHAR` | `NOT NULL`, `CHECK IN ('MALE', 'FEMALE', 'MIXED', 'UNKNOWN')` (`000013`, `000024`, `000036`) | - | 성별 (`MALE`, `FEMALE`, `MIXED`: 혼성, `UNKNOWN`: 알 수 없음) |
| `profile_image_url` | `VARCHAR` | `NULL` | - | 프로필 이미지 URL. CloudFront `/artists/profiles/*`로 서빙되며 `https://<사이트>/artists/profiles/<key>` 또는 같은 출처 경로 `/artists/profiles/<key>`(`000033` 이전 업로드) 형식 |
| `rating_sum` | `DOUBLE PRECISION` | `NOT NULL` | `0` | 참가 이벤트 평균 평점의 합계 (이벤트 평점/수정 시 동기화) |
| `rating_count` | `INTEGER` | `NOT NULL` | `0` | 평점이 매겨진 참가 이벤트 수 (이벤트 평점/수정 시 동기화) |
| `status` | `VARCHAR` | `NOT NULL` | `'PENDING'` | 승인 상태 (`PENDING`, `APPROVED`, `REJECTED`) |
| `author_id` | `UUID` | `FK -> users(id) ON DELETE SET NULL` | - | 최초 등록자 ID |
| `credit_score` | `INTEGER` | `NOT NULL` (`000021`) | `0` | 커뮤니티 신용 순점수 (`+1`/`-1` 합계) |
| `credit_count` | `INTEGER` | `NOT NULL` (`000021`) | `0` | 누적 신용 투표 수 |
| `high_credit_since` | `TIMESTAMPTZ` | `NULL` (`000021`) | - | 승격 기준(`>=5표 & >=+5점`) 최초 도달 시각 (24h 유지 시 자동 승격) |
| `low_credit_since` | `TIMESTAMPTZ` | `NULL` (`000021`) | - | 삭제 기준(`>=5표 & <=-5점`) 최초 도달 시각 (24h 유지 시 자동 삭제) |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL` | `NOW()` | 생성 시각 |
| `updated_at` | `TIMESTAMPTZ` | `NOT NULL` | `NOW()` | 수정 시각 |

**활성 인덱스**:
- `idx_artists_lower_name_pattern`: `ON artists (LOWER(official_name) varchar_pattern_ops)`
- `idx_artists_hiragana_pattern`: `ON artists (hiragana varchar_pattern_ops)`
- `idx_artists_pending_credit_lifecycle` (`000021`): `ON artists (high_credit_since, low_credit_since) WHERE status = 'PENDING'`

#### 4) `venues` — 공연장(회장) 정보

> `000038`에서 미사용 `google_map_id`(Google Maps Place ID) 컬럼과 `idx_venues_google_map_id` 인덱스가 제거되었습니다. 위치 정보는 OpenStreetMap에서 가져옵니다.

| 컬럼명 | 데이터 타입 | 제약 조건 | 기본값 | 설명 |
| :--- | :--- | :--- | :--- | :--- |
| `id` | `UUID` | `PRIMARY KEY` | `uuid_generate_v4()` | 공연장 고유 식별자 |
| `official_name` | `VARCHAR` | `NOT NULL` | - | 공연장 공식 이름 |
| `english_name` | `VARCHAR` | `NULL` (`000039`) | - | 영문 이름 (선택, 영문 자동완성 검색용) |
| `normalized_english_name` | `TEXT` | `GENERATED ALWAYS ... STORED` (`000039`) | - | `english_name`을 NFKC·소문자·공백 제거한 값 (`normalized_name`과 같은 규칙, 검색 전용) |
| `address` | `VARCHAR` | `NOT NULL` | - | 공연장 주소 |
| `latitude` | `DOUBLE PRECISION` | `NOT NULL` | - | 위도 (`-90` ~ `90`) |
| `longitude` | `DOUBLE PRECISION` | `NOT NULL` | - | 경도 (`-180` ~ `180`) |
| `related_links` | `TEXT[]` | `NULL` | - | 관련 웹사이트 URL 배열 |
| `capacity` | `INTEGER` | `NULL` | - | 수용 인원 |
| `rating_sum` | `DOUBLE PRECISION` | `NOT NULL` | `0` | 개최 이벤트 평균 평점의 합계 (이벤트 평점/수정 시 동기화) |
| `rating_count` | `INTEGER` | `NOT NULL` | `0` | 평점이 매겨진 개최 이벤트 수 (이벤트 평점/수정 시 동기화) |
| `status` | `VARCHAR` | `NOT NULL` | `'PENDING'` | 승인 상태 (`PENDING`, `APPROVED`, `REJECTED`) |
| `author_id` | `UUID` | `FK -> users(id) ON DELETE SET NULL` | - | 최초 등록자 ID |
| `credit_score` | `INTEGER` | `NOT NULL` (`000021`) | `0` | 커뮤니티 신용 순점수 (`+1`/`-1` 합계) |
| `credit_count` | `INTEGER` | `NOT NULL` (`000021`) | `0` | 누적 신용 투표 수 |
| `high_credit_since` | `TIMESTAMPTZ` | `NULL` (`000021`) | - | 승격 기준(`>=5표 & >=+5점`) 최초 도달 시각 (24h 유지 시 자동 승격) |
| `low_credit_since` | `TIMESTAMPTZ` | `NULL` (`000021`) | - | 삭제 기준(`>=5표 & <=-5점`) 최초 도달 시각 (24h 유지 시 자동 삭제) |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL` | `NOW()` | 생성 시각 |
| `updated_at` | `TIMESTAMPTZ` | `NOT NULL` | `NOW()` | 수정 시각 |

**활성 인덱스**:
- `idx_venues_location`: `ON venues (latitude, longitude)`
- `idx_venues_lower_name_pattern`: `ON venues (LOWER(official_name) varchar_pattern_ops)`
- `idx_venues_pending_credit_lifecycle` (`000021`): `ON venues (high_credit_since, low_credit_since) WHERE status = 'PENDING'`
- `idx_venues_normalized_english_name_trgm` (`000039`): `ON venues USING gin (normalized_english_name gin_trgm_ops) WHERE status != 'REJECTED'`

#### 5) `events` — 이벤트(공연/행사) 정보
> `000015`에서 미사용 `poster_image_url` 컬럼이 제거되었으며, `000021`에서 지속 시간 기반 신용 점수 컬럼이, `000026`에서 UO(울트라 오렌지) 효과 컬럼이, `000027`에서 `event_type`(단일/기간 이벤트) 컬럼이, `000034`에서 `category`(이벤트 카테고리) 컬럼이 추가되었습니다.

| 컬럼명 | 데이터 타입 | 제약 조건 | 기본값 | 설명 |
| :--- | :--- | :--- | :--- | :--- |
| `id` | `UUID` | `PRIMARY KEY` | `uuid_generate_v4()` | 이벤트 고유 식별자 |
| `title` | `VARCHAR` | `NOT NULL` | - | 이벤트 제목 |
| `venue_id` | `UUID` | `FK -> venues(id) ON DELETE SET NULL` | - | 개최 공연장 ID |
| `opening_time` | `TIMESTAMPTZ` | `NULL` | - | 개장(Open) 시각 |
| `start_time` | `TIMESTAMPTZ` | `NOT NULL` | - | 시작(Start) 시각 |
| `end_time` | `TIMESTAMPTZ` | `NOT NULL` | - | 종료(End) 시각 |
| `related_links` | `TEXT[]` | `NULL` | - | 예매/공식 안내 링크 배열 |
| `rating_sum` | `DOUBLE PRECISION` | `NOT NULL` | `0` | 참가자 평점(`1`~`5`) 총합 |
| `rating_count` | `INTEGER` | `NOT NULL` | `0` | 평점 참여 인원 수 |
| `status` | `VARCHAR` | `NOT NULL` | `'PENDING'` | 승인 상태 (`PENDING`, `APPROVED`, `REJECTED`) |
| `author_id` | `UUID` | `FK -> users(id) ON DELETE SET NULL` | - | 최초 등록자 ID |
| `credit_score` | `INTEGER` | `NOT NULL` (`000021`) | `0` | 커뮤니티 신용 순점수 (`+1`/`-1` 합계) |
| `credit_count` | `INTEGER` | `NOT NULL` (`000021`) | `0` | 누적 신용 투표 수 |
| `high_credit_since` | `TIMESTAMPTZ` | `NULL` (`000021`) | - | 승격 기준(`>=5표 & >=+5점`) 최초 도달 시각 (24h 유지 시 자동 승격) |
| `low_credit_since` | `TIMESTAMPTZ` | `NULL` (`000021`) | - | 삭제 기준(`>=5표 & <=-5점`) 최초 도달 시각 (24h 유지 시 자동 삭제) |
| `ultra_orange_count` | `INTEGER` | `NOT NULL`, `CHECK (>= 0)` (`000026`) | `0` | UO 누적 개수 (`ultra_orange_expires_at > NOW()`일 때만 유효) |
| `ultra_orange_expires_at` | `TIMESTAMPTZ` | `NULL` (`000026`) | - | UO 효과 만료 시각 (1개당 10분 연장) |
| `event_type` | `VARCHAR` | `NOT NULL`, `CHECK IN ('SINGLE','PERIOD')` (`000027`) | `'SINGLE'` | 이벤트 종류. `PERIOD`(전시회·팝업 스토어 등)는 `start_time` = 시작일+개점 시각, `end_time` = 종료일+폐점 시각(JST)이며 `opening_time`은 사용하지 않음. 등록 후 변경 불가 |
| `category` | `VARCHAR` | `NOT NULL`, `CHECK IN ('LIVE','EXHIBITION','POPUP_STORE','FAN_MEETING','TALK_SHOW','FESTIVAL','READING','MUSICAL','PLAY','OTHER')` (`000034`) | `'OTHER'` | 이벤트 카테고리(라이브·전시회·팝업 스토어·팬미팅·토크쇼·페스티벌·낭독회·뮤지컬·연극·기타). 이벤트당 하나 |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL` | `NOW()` | 생성 시각 |
| `updated_at` | `TIMESTAMPTZ` | `NOT NULL` | `NOW()` | 수정 시각 |

**활성 인덱스**:
- `idx_events_start_time`: `ON events (start_time)`
- `idx_events_ultra_orange_expires_at` (`000026`): `ON events (ultra_orange_expires_at) WHERE ultra_orange_expires_at IS NOT NULL`
- `idx_events_time_venue`: `ON events (venue_id, start_time, end_time)`
- `idx_events_category_end_time` (`000034`): `ON events (category, end_time)` (카테고리 필터 + 기간 조회용)
- `idx_events_active_created_at` (`000020`): `ON events (created_at DESC, id) WHERE status <> 'REJECTED'` (신규 이벤트 알림/필터 조회용 부분 인덱스)
- `idx_events_pending_credit_lifecycle` (`000021`): `ON events (high_credit_since, low_credit_since) WHERE status = 'PENDING'`

#### 6) `event_artists` — 이벤트-출연자 N:M 매핑
| 컬럼명 | 데이터 타입 | 제약 조건 | 설명 |
| :--- | :--- | :--- | :--- |
| `event_id` | `UUID` | `PK (1)`, `FK -> events(id) ON DELETE CASCADE` | 이벤트 ID |
| `artist_id` | `UUID` | `PK (2)`, `FK -> artists(id) ON DELETE CASCADE` | 아티스트 ID |

**활성 인덱스**:
- `idx_event_artists_artist_id`: `ON event_artists (artist_id)`

---

### 2.3. 참여·평점·소셜·스레드·시스템 도메인

#### 7) `event_threads` — 이벤트 하위 스레드(커뮤니티/댓글)
이벤트별 상세 정보, 팁, 후기 등 유저들이 자유롭게 작성하는 하위 커뮤니티 스레드입니다.

| 컬럼명 | 데이터 타입 | 제약 조건 | 기본값 | 설명 |
| :--- | :--- | :--- | :--- | :--- |
| `id` | `UUID` | `PK` | `uuid_generate_v4()` | 스레드 고유 식별자 |
| `event_id` | `UUID` | `NOT NULL`, `FK -> events(id) ON DELETE CASCADE` | - | 소속 이벤트 ID |
| `author_id` | `UUID` | `FK -> users(id) ON DELETE SET NULL` | - | 작성자 ID (회원 탈퇴 시 보존) |
| `content` | `TEXT` | `NOT NULL`, `CHECK (char_length(content) BETWEEN 1 AND 1000)` | - | 스레드 본문 (1~1,000자) |
| `recommend_count` | `INTEGER` | `NOT NULL`, `CHECK (recommend_count >= 0)` | `0` | 누적 추천 수 |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL` | `NOW()` | 작성 시각 |
| `updated_at` | `TIMESTAMPTZ` | `NOT NULL` | `NOW()` | 수정 시각 |

**활성 인덱스**:
- `idx_event_threads_event_ranking`: `ON event_threads (event_id, recommend_count DESC, created_at DESC, id DESC)` (추천순 정렬 및 복합 커서 페이지네이션 전용 인덱스)
- `idx_event_threads_author_id`: `ON event_threads (author_id)` (작성자 탈퇴 시 SET NULL 처리 가속)

#### 8) `thread_recommendations` — 스레드 유저 추천 매핑
유저당 스레드 1회 추천을 보장하는 N:M 매핑 테이블입니다.

| 컬럼명 | 데이터 타입 | 제약 조건 | 기본값 | 설명 |
| :--- | :--- | :--- | :--- | :--- |
| `user_id` | `UUID` | `PK (1)`, `FK -> users(id) ON DELETE CASCADE` | - | 추천한 유저 ID |
| `thread_id` | `UUID` | `PK (2)`, `FK -> event_threads(id) ON DELETE CASCADE` | - | 추천 대상 스레드 ID |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL` | `NOW()` | 추천 시각 |

**활성 인덱스**:
- `idx_thread_recommendations_thread_id`: `ON thread_recommendations (thread_id)` (스레드 삭제 시 CASCADE 처리 가속)

#### 8-1) `event_thread_replies` — 스레드 답글 (`000041`)
스레드에 다는 답글입니다. 깊이는 1단(스레드 → 답글)이며 추천은 없습니다.

| 컬럼명 | 데이터 타입 | 제약 조건 | 기본값 | 설명 |
| :--- | :--- | :--- | :--- | :--- |
| `id` | `UUID` | `PK` | `uuid_generate_v4()` | 답글 ID |
| `thread_id` | `UUID` | `NOT NULL`, `FK -> event_threads(id) ON DELETE CASCADE` | - | 소속 스레드 ID |
| `author_id` | `UUID` | `FK -> users(id) ON DELETE SET NULL` | - | 작성자 ID (탈퇴 시 보존) |
| `content` | `TEXT` | `NOT NULL`, `CHECK (char_length(content) BETWEEN 1 AND 1000)` | - | 답글 본문 |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL` | `NOW()` | 작성 시각 |

**활성 인덱스**:
- `idx_event_thread_replies_thread`: `ON (thread_id, created_at, id)` (오래된 순 커서 페이지네이션, `replyCount` 집계)
- `idx_event_thread_replies_author`: `ON (author_id, created_at)` (탈퇴 시 SET NULL, 봇 24시간 답글 수 집계)

#### 8-2) `user_notifications` — 답글·멘션·신고 알림 (`000041`, `000042`)
답글·멘션은 글 하나당 수신자 한 명에게 알림 하나입니다 (부분 UNIQUE 인덱스 `uq_user_notifications_source`: `(recipient_id, thread_id, reply_id) NULLS NOT DISTINCT WHERE kind <> 'REPORT'`). 관리자에게 가는 신고 알림(`REPORT`)은 그와 별개로 글 하나당 하나입니다 (`uq_user_notifications_report`, `WHERE kind = 'REPORT'`). 내 스레드에 달린 답글이 나를 멘션해도 `THREAD_REPLY` 하나만 남습니다. 본인 행동과 차단 관계(양방향)인 행위자의 답글·멘션 알림은 만들지 않고, 만든 뒤 차단한 경우 조회에서 제외합니다. 신고 알림은 모더레이션이므로 차단 관계와 무관하게 만들고 조회하며, 같은 글에 새 신고가 들어오면 기존 알림의 행위자를 최근 신고자로 바꾸고 `created_at`을 갱신하고 `read_at`을 비워 다시 안 읽음으로 올립니다(`UpsertReportNotification`).

| 컬럼명 | 데이터 타입 | 제약 조건 | 기본값 | 설명 |
| :--- | :--- | :--- | :--- | :--- |
| `id` | `UUID` | `PK` | `uuid_generate_v4()` | 알림 ID |
| `recipient_id` | `UUID` | `NOT NULL`, `FK -> users(id) ON DELETE CASCADE` | - | 받는 유저 |
| `kind` | `VARCHAR` | `NOT NULL`, `CHECK (kind IN ('THREAD_REPLY', 'MENTION', 'REPORT'))` | - | 알림 종류 (`REPORT`는 `000042`) |
| `actor_id` | `UUID` | `FK -> users(id) ON DELETE SET NULL` | - | 알림을 만든 유저 |
| `thread_id` | `UUID` | `NOT NULL`, `FK -> event_threads(id) ON DELETE CASCADE` | - | 관련 스레드 |
| `reply_id` | `UUID` | `FK -> event_thread_replies(id) ON DELETE CASCADE` | - | 관련 답글 (`NULL` = 스레드 본문 멘션) |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL` | `NOW()` | 생성 시각 |
| `read_at` | `TIMESTAMPTZ` | - | - | 읽은 시각 (`NULL` = 안 읽음) |

**활성 인덱스**:
- `idx_user_notifications_recipient`: `ON (recipient_id, created_at DESC, id DESC)` (최신순 커서 조회)
- `idx_user_notifications_unread`: `ON (recipient_id) WHERE read_at IS NULL` (안 읽은 수)
- `idx_user_notifications_actor` / `_reply` (부분) / `_thread`: FK SET NULL·CASCADE 가속

#### 8-3) `content_reports` — 스레드·답글 신고 (`000042`)
대상 글이 지워져도 기록이 남도록 신고 당시 본문 사본(`target_content`)을 두고, 대상·작성자·신고자·처리자 FK는 모두 `ON DELETE SET NULL`입니다. 답글 신고도 부모 스레드(`thread_id`)를 함께 기록합니다. 글이 삭제되면 걸린 `OPEN` 신고는 같은 트랜잭션에서 `RESOLVED`가 됩니다(서비스 코드). 자동 숨김은 없습니다.

| 컬럼명 | 데이터 타입 | 제약 조건 | 기본값 | 설명 |
| :--- | :--- | :--- | :--- | :--- |
| `id` | `UUID` | `PK` | `uuid_generate_v4()` | 신고 ID |
| `reporter_id` | `UUID` | `FK -> users(id) ON DELETE SET NULL` | - | 신고자 |
| `target_kind` | `VARCHAR` | `NOT NULL`, `CHECK (target_kind IN ('THREAD', 'REPLY'))` | - | 대상 종류 |
| `thread_id` | `UUID` | `FK -> event_threads(id) ON DELETE SET NULL` | - | 신고된 스레드 또는 답글의 부모 스레드 |
| `reply_id` | `UUID` | `FK -> event_thread_replies(id) ON DELETE SET NULL`, 스레드 신고면 `NULL` (`chk_content_reports_thread_target`) | - | 신고된 답글 |
| `target_author_id` | `UUID` | `FK -> users(id) ON DELETE SET NULL` | - | 대상 글 작성자 |
| `target_content` | `TEXT` | `NOT NULL` | - | 신고 당시 본문 사본 |
| `reason` | `VARCHAR` | `NOT NULL`, `CHECK (reason IN ('SPAM', 'HARASSMENT', 'PERSONAL_INFO', 'INAPPROPRIATE', 'OTHER'))` | - | 사유 |
| `note` | `TEXT` | `NOT NULL`, `CHECK (char_length(note) <= 500)` | `''` | 메모 |
| `status` | `VARCHAR` | `NOT NULL`, `CHECK (status IN ('OPEN', 'RESOLVED', 'DISMISSED'))` | `'OPEN'` | 처리 상태 |
| `resolved_by` | `UUID` | `FK -> users(id) ON DELETE SET NULL` | - | 처리한 유저 (글 삭제자 또는 기각한 관리자) |
| `resolved_at` | `TIMESTAMPTZ` | - | - | 처리 시각 |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL` | `NOW()` | 신고 시각 |

**활성 인덱스**:
- `uq_content_reports_thread` / `uq_content_reports_reply`: 부분 UNIQUE `(reporter_id, thread_id) WHERE target_kind = 'THREAD'` / `(reporter_id, reply_id) WHERE target_kind = 'REPLY'` (같은 유저의 중복 신고 방지, 대상이 지워져 `NULL`이면 충돌 없음)
- `idx_content_reports_status`: `ON (status, created_at DESC, id DESC)` (관리자 목록 커서)
- `idx_content_reports_thread` / `_reply` (부분): 글 삭제 시 미처리 신고 처리, SET NULL 가속
- `idx_content_reports_reporter`: `ON (reporter_id, created_at)` (봇 24시간 신고 수, 탈퇴 시 SET NULL)
- `idx_content_reports_target_author` / `_resolved_by` (부분): 탈퇴 시 SET NULL 가속

#### 8-4) `mascot_locations` — 마스코트 봇의 이동 (`000044`)
봇마다 최근 이동 한 건만 둡니다. 현재 위치는 저장하지 않고 좌표와 시각에서 계산합니다.

| 컬럼 | 타입 | 제약 조건 | 설명 |
| :--- | :--- | :--- | :--- |
| `user_id` | `UUID` | `PK`, `FK -> users(id) ON DELETE CASCADE` | 봇 계정 |
| `event_id` | `UUID` | `FK -> events(id) ON DELETE SET NULL` | 목적지 이벤트 |
| `from_latitude` / `from_longitude` | `DOUBLE PRECISION` | `NOT NULL` | 출발지 |
| `to_latitude` / `to_longitude` | `DOUBLE PRECISION` | `NOT NULL` | 목적지 공연장 좌표 사본 (이벤트가 지워져도 다음 출발지로 사용) |
| `departed_at` / `arrives_at` | `TIMESTAMPTZ` | `NOT NULL`, `CHECK (arrives_at > departed_at)` | 출발·도착 시각 |
| `thread_posted_at` | `TIMESTAMPTZ` | `NULL` | 이번에 머무는 동안 스레드를 쓴 시각. 글을 지워도 남고, 다음 출발 때 비워짐 |
| `ultra_orange_used_at` | `TIMESTAMPTZ` | `NULL` (`000046`) | 이번에 머무는 동안 UO를 쓴 시각. 다음 출발 때 비워짐 |

- `idx_mascot_locations_event`: 이벤트 삭제 시 SET NULL 가속

#### 8-5) `mascot_heartbeats` — 마스코트 봇의 활동 신호 (`000045`)
봇마다 마지막 신호 한 건만 둡니다. 15분 동안 신호가 없으면 활동 중이 아닌 것으로 봅니다.

| 컬럼 | 타입 | 제약 조건 | 설명 |
| :--- | :--- | :--- | :--- |
| `user_id` | `UUID` | `PK`, `FK -> users(id) ON DELETE CASCADE` | 봇 계정 |
| `seen_at` | `TIMESTAMPTZ` | `NOT NULL` | 마지막 신호 시각 |

#### 9) 데이터 신뢰도 및 수정 요청 테이블 (`000021`, 5개)
- **`event_credit_votes`** / **`artist_credit_votes`** / **`venue_credit_votes`**: 엔티티별 1인 1표 신용 투표
  - `user_id (UUID PK(1), FK -> users(id) ON DELETE CASCADE)`
  - `event_id` / `artist_id` / `venue_id (UUID PK(2), FK -> 대상 테이블(id) ON DELETE CASCADE)`
  - `score (INTEGER NOT NULL CHECK IN (1, -1))`, `created_at (TIMESTAMPTZ)`, `updated_at (TIMESTAMPTZ)`
- **`modification_requests`**: 공인(`APPROVED`) 데이터 필드별 변경 제안 (`trust_score`가 필요 점수(대상의 `credit_score + 1`, 5~10) 이상 또는 `-5` 이하 도달 및 관리자 반영 시 즉시 삭제)
  - `id (UUID PK)`, `entity_type (VARCHAR CHECK IN ('EVENT', 'ARTIST', 'VENUE'))`, `entity_id (UUID NOT NULL)`
  - `author_id (UUID FK -> users(id) ON DELETE SET NULL)`, `proposed_data (JSONB NOT NULL)`, `reason (TEXT NOT NULL DEFAULT '')`
  - `status (VARCHAR NOT NULL DEFAULT 'PENDING' CHECK IN ('PENDING', 'APPLIED'))`
  - `trust_score (INTEGER DEFAULT 0)`, `trust_count (INTEGER DEFAULT 0)`, `high_trust_since (TIMESTAMPTZ)`, `low_trust_since (TIMESTAMPTZ)`, `resolved_at (TIMESTAMPTZ)`, `created_at`, `updated_at`
  - 인덱스: `idx_mod_requests_entity (entity_type, entity_id, status, created_at DESC)`, `idx_mod_requests_pending_trust (high_trust_since, low_trust_since) WHERE status = 'PENDING'`
- **`modification_request_votes`**: 수정 요청 1인 1표 신뢰 투표
  - `user_id (UUID PK(1), FK -> users(id) ON DELETE CASCADE)`
  - `request_id (UUID PK(2), FK -> modification_requests(id) ON DELETE CASCADE)`
  - `score (INTEGER NOT NULL CHECK IN (1, -1))`, `created_at (TIMESTAMPTZ)`, `updated_at (TIMESTAMPTZ)`

#### 10) 기타 상호작용 및 시스템 테이블 (6개)
- **`event_user_actions`**: `user_id (UUID PK, FK)`, `event_id (UUID PK, FK)`, `status (INT: 1=체크/북마크, 2=참가)`
  - `idx_event_user_actions_event_attendees`: `ON event_user_actions (event_id) WHERE status = 2` (이벤트별 참가자 카운트/목록 조회용 Partial Index)
  - `idx_event_user_actions_user_status_event` (`000019`): `ON event_user_actions (user_id, status, event_id)` (유저별 북마크/참가 이벤트 맵 필터 조회 최적화)
- **`user_event_ratings`**: `user_id (UUID PK, FK)`, `event_id (UUID PK, FK)`, `score (INT CHECK 1..5)`
- **`user_follows`**: `follower_id (UUID PK, FK)`, `followee_id (UUID PK, FK)`, `created_at (TIMESTAMPTZ)`
- **`user_blocks`**: `blocker_id (UUID PK, FK)`, `blocked_id (UUID PK, FK)`, `created_at (TIMESTAMPTZ)`
- **`user_artist_follows`**: `user_id (UUID PK, FK)`, `artist_id (UUID PK, FK)`, `created_at (TIMESTAMPTZ)`
- **`daily_visits`**: `visit_date (DATE PK)`, `visit_count (INT)`

---

## 3. 🧹 `000015` 스키마 클린업 완료 내역

1. **삭제된 테이블 (4개)**:
   - `history_reports`, `event_histories` (위키 수정 이력 및 신고 기능 제거)
   - `user_artist_ratings`, `user_venue_ratings` (아티스트/공연장 자체 신용평가 제거)
2. **삭제된 컬럼 (5개)**:
   - `events.poster_image_url`
   - `artists.credit_score`, `artists.credit_count`
   - `venues.credit_score`, `venues.credit_count`
3. **일원화된 평점 아키텍처**:
   - 아티스트와 공연장의 `rating_sum`, `rating_count`는 오직 **참가/개최한 이벤트들의 평균 평점 합계 및 이벤트 수**로만 산출됩니다.
   - 이벤트 평점 등록(`RateEvent`) 및 이벤트 수정(`UpdateEvent`) 트랜잭션 시점에 `RecalculateVenueRatingFromEvents`, `RecalculateArtistRatingFromEvents`, `RecalculateEventArtistsRatingFromEvents`로 즉시 갱신되며, 모든 조회 쿼리(`GetArtist`, `ListArtists`, `GetArtistsForEvent`, `ListFollowingArtists`, `GetVenue`, `SearchVenues`, `ListEvents`)는 서브쿼리 없이 캐시된 컬럼을 직접 읽도록 최적화되었습니다.
4. **삭제된 중복 인덱스 (3개)**:
   - `idx_artists_name_pattern` (`idx_artists_lower_name_pattern`으로 대체됨)
   - `idx_venues_name_pattern` (`idx_venues_lower_name_pattern`으로 대체됨)
   - `idx_events_venue_id` (`idx_events_time_venue` 복합 인덱스의 선두 컬럼으로 대체됨)

---

## 4. 🚀 `000016` 이벤트 스레드(커뮤니티) 스키마 보강 내역

1. **추천순 복합 커서 인덱스 적용 (`idx_event_threads_event_ranking`)**:
   - 기존의 단순 `(event_id, recommend_count DESC)` 인덱스를 삭제하고, `(event_id, recommend_count DESC, created_at DESC, id DESC)` 복합 B-Tree 인덱스를 생성했습니다.
   - 이를 통해 추천수 동점 상황에서도 `(t.recommend_count, t.created_at, t.id) < (...)` 튜플 비교 쿼리가 인덱스 스캔만으로 고속 처리됩니다.
2. **외래키 인덱스 보강**:
   - `idx_event_threads_author_id`: 유저 탈퇴 시 `ON DELETE SET NULL` 동작 가속.
   - `idx_thread_recommendations_thread_id`: `thread_recommendations`의 복합 PK가 `(user_id, thread_id)` 순서이므로, 스레드 삭제 시 `thread_id` 기준 CASCADE 삭제가 테이블 풀스캔 없이 즉시 처리되도록 인덱스를 추가했습니다.
3. **데이터 무결성 제약조건 및 타임스탬프 추가**:
   - `chk_event_threads_content_length`: 본문 길이 1~1,000자 제한 (`NOT VALID`).
   - `chk_event_threads_recommend_count_non_negative`: 추천수 음수 방지(`recommend_count >= 0`, `NOT VALID`).
   - `thread_recommendations.created_at`: 추천 발생 시각 타임스탬프 컬럼 추가.

---

## 5. 🐦 `000017` ~ `000018` 인증 및 X OAuth 확장 내역

1. **`000017_add_verification_attempts`**:
   - `verification_tokens.attempts` 컬럼 추가로 6자리 이메일 인증 코드 브루트포스 방어(최대 5회).
   - 기존 Google 소셜 로그인 계정의 `users.is_email_verified = true` 일괄 보정.
2. **`000018_add_x_oauth` (`users` 테이블)**:
   - `x_id VARCHAR UNIQUE`: X의 불변 유저 ID 저장 및 `GetUserByXID` 1:1 계정 식별.
   - `x_username VARCHAR`: UI 표시 및 로그인 시 최신 X 핸들(`@username`) 동기화용 컬럼.
   - 이메일 없는 X 가입 계정은 PostgreSQL의 `UNIQUE` 컬럼 `NULL` 중복 허용 특성을 이용해 `email = NULL`, `is_email_verified = false`로 저장됩니다.
3. **비관계형 단기 상태 저장소 (`DynamoDB OAuthStatesTable`)**:
   - X OAuth 2.0의 PKCE `code_verifier`, SHA-256 해시 `state_hash`(PK), `mode` (`login` / `link` / `reauth`), `user_id`, `expires_at`(TTL)은 장기 데이터인 PostgreSQL이 아닌 AWS DynamoDB `OAuthStatesTable`에 저장하고 조건부 `DeleteItem`으로 원자적 1회 소비를 보장합니다.

---

## 6. 🗺️ `000019` ~ `000020` 개인화 맵 필터·신규 이벤트 알림 인덱스 및 쿼리 최적화 내역

1. **`000019_add_event_user_actions_user_status_index`**:
   - `idx_event_user_actions_user_status_event ON event_user_actions (user_id, status, event_id)` 복합 인덱스를 추가했습니다.
   - 기존 `event_user_actions`의 PK `(user_id, event_id)` 및 Partial Index `(event_id) WHERE status = 2`만으로는 특정 유저의 북마크(`status = 1`) 또는 참가(`status = 2`) 이벤트만 선별할 때 불필요한 행 스캔이 발생하던 점을 개선해 DS920+ NAS 디스크 I/O를 절감합니다.
2. **`000020_add_artist_notification_indexes_and_default`**:
   - `idx_events_active_created_at ON events (created_at DESC, id) WHERE status <> 'REJECTED'` 부분 인덱스를 추가해 팔로우 출연자의 신규 등록 이벤트 알림 피드 및 `createdAfter` 지도 필터 조회 속도를 개선했습니다.
   - `users.last_artist_feed_checked_at` 기본값을 `NOW()`로 변경하고 기존 `'1970-01-01 00:00:00+00'` 행을 현재 시각으로 보정해 신규 가입자·기존 사용자에게 과거 이벤트가 대량 미확인으로 노출되는 현상을 방지했습니다.
3. **팔로우한 출연자 이벤트 및 신규 알림 다중 조인 최적화 (`ListFollowingArtistsEventsForMap`, `ListFollowingArtistEvents`, `CountUnreadFollowingArtistEvents`)**:
   - `user_artist_follows`의 PK `(user_id, artist_id)` ➔ `event_artists`의 `idx_event_artists_artist_id` ➔ `events`의 `idx_events_start_time`·`idx_events_active_created_at` 인덱스를 조합하고, `followed_event_ids` / `matched_events` CTE로 중복 없이 이벤트를 집계합니다.
   - 알림 피드 및 `createdAfter` 스냅샷 모드에서는 `e.status <> 'REJECTED'`, `e.end_time >= NOW()`, `e.author_id IS DISTINCT FROM user_id`, `e.created_at > GREATEST(threshold, uaf.created_at)` 조건으로 이미 종료된 일정, 본인 등록 이벤트, 팔로우 이전 등록 이벤트를 제외합니다.

---

## 7. 🛡️ `000021` 신용 점수 및 공인 데이터 수정 요청 확장 내역

상세 운영 정책(수정 리퀘스트의 필드별 분리 등록 및 임계 도달 시 즉시 반영·삭제 포함)은 [데이터 신뢰도 시스템 문서](./DATA_GOVERNANCE_AND_CREDIT_POLICY.md)를 참고하세요.

1. **엔티티 신용 점수 & 지속 타임스탬프 컬럼 (`events`, `artists`, `venues`)**:
   - `credit_score` (`INTEGER DEFAULT 0`), `credit_count` (`INTEGER DEFAULT 0`), `high_credit_since` (`TIMESTAMPTZ`), `low_credit_since` (`TIMESTAMPTZ`) 컬럼 추가.
   - `WHERE status = 'PENDING'` 부분 인덱스(`idx_events_pending_credit_lifecycle`, `idx_artists_pending_credit_lifecycle`, `idx_venues_pending_credit_lifecycle`)로 24시간 지속 승격/삭제 스캔을 최적화합니다.
2. **신용 투표 테이블 (`event_credit_votes`, `artist_credit_votes`, `venue_credit_votes`)**:
   - `(user_id, <entity>_id)` 복합 PK 및 `score IN (1, -1)` 제약조건으로 유저당 1표 중복 투표를 방지합니다.
3. **수정 요청 및 신뢰 투표 테이블 (`modification_requests`, `modification_request_votes`)**:
   - `modification_requests`: `entity_type IN ('EVENT', 'ARTIST', 'VENUE')`, `entity_id`, `author_id (ON DELETE SET NULL)`, `proposed_data (JSONB)`, `reason`, `status IN ('PENDING', 'APPLIED')`, `trust_score`, `trust_count`, `high_trust_since`, `low_trust_since`, `resolved_at`.
   - `modification_request_votes`: `(user_id, request_id)` 복합 PK 및 `score IN (1, -1)` 제약조건.

## 8. 🏅 `000023` 유저 포인트(경험치·토큰) 내역

1. **`users.experience` / `users.tokens`**: 액션마다 같은 양이 쌓입니다. 경험치는 소모되지 않고, 레벨은 서버에서 `25·L·(L−1)` 누적 경험치 기준으로 계산합니다(`service.LevelForExperience`).
2. **지급 원장 없음** (`000023`의 `user_point_ledger`는 `000040`에서 삭제): 지급·회수는 원본 행의 생성·삭제·상태 전환이 일어난 같은 트랜잭션에서 `AwardUserPoints`(1회분 지급)와 `RevokeUserPoints`(유저 목록 × 1회분 회수)로 처리합니다. 원본 행이 있으면 지급된 것으로 봅니다(`service/points.go`).
   | 액션 | 지급 | 회수 |
   | :--- | :--- | :--- |
   | 작성 `CREATE_EVENT`·`CREATE_ARTIST`·`CREATE_VENUE` (30/20/20) | 생성 시 | `PENDING` 상태에서 삭제될 때(본인·관리자 삭제, 투표 삭제) `author_id`에서. **승인된 콘텐츠는 관리자가 삭제해도 회수하지 않음** |
   | `CREATE_THREAD` (5) | 생성 시 | 스레드 삭제 시 `author_id`에서 (이벤트 삭제로 CASCADE될 때는 회수 안 함) |
   | `CREATE_MODIFICATION_REQUEST` (10) | 생성 시 | 거부(신뢰 투표 하한, 본인·관리자 삭제) 시 `author_id`에서. 반영(APPLIED)·기간 만료·적용 불가는 회수 안 함 |
   | `ATTEND_EVENT` (5) | `event_user_actions.status`가 새로 2가 될 때(`AttendEvent` 영향 행 1) | 2에서 벗어날 때(`LeaveEventAttendance` 영향 행 1) |
   | `RATE_EVENT` (3) | 새 평가(`RateEvent`의 `inserted`) | 평가 삭제(`DeleteUserEventRating`이 행 반환) |
   | `VOTE_CREDIT`·`VOTE_MODIFICATION_REQUEST` (2) | 새 투표(`Upsert*Vote`의 `inserted`, 점수 변경은 지급 없음) | 투표 취소(삭제 영향 행 1). `VOTE_CREDIT`은 작성자 수정으로 투표가 초기화될 때도 회수 |
   | `RECOMMEND_THREAD` (1) | 추천 행 삽입 | 추천 행 삭제 |

3. **정책**: 대상이 삭제돼 원본 행이 CASCADE로 사라질 때는 회수하지 않습니다. 경험치는 0 아래로 내려가지 않지만, 토큰(UO)은 `000026`부터 이미 소모한 만큼 음수(빚)로 남아 다음 지급분에서 차감됩니다(참가→사용→참가 취소 반복 파밍 방지). 회수량은 회수 시점의 `pointRewards`이므로 지급량을 바꾸면 이미 지급된 양과 회수량이 달라질 수 있습니다. 크레딧 투표는 `PENDING` 엔티티에만 받습니다(그 외 `409`).

## 9. 🍊 `000026` UO(울트라 오렌지)

1. **재원**: 기존 `users.tokens`를 UI에서 "UO"로 표기합니다(컬럼·API 필드명 `tokens`는 호환을 위해 유지). `CHECK (tokens >= 0)`을 제거해 회수 시 음수 잔액을 허용합니다.
2. **사용**(`POST /events/{eventId}/ultra-orange`, 1회 1~100개): 한 트랜잭션에서 이벤트 행 잠금(`GetEventForUpdate`) → `APPROVED` 여부 확인(승인 전 이벤트의 상시 노출 방지) → 종료 여부 확인 → 잔액 조건부 차감(`SpendUserTokens`, `tokens >= amount`) → 효과 누적(`AddEventUltraOrange`). 봇 계정은 이벤트를 잠그기 전에 `mascot_locations`를 잠가, 머무는 이벤트인지와 이번에 이미 썼는지를 확인합니다(1회 최대 5개).
3. **효과 규칙**: 효과 중(`ultra_orange_expires_at > NOW()`)이면 개수를 더하고 만료를 `개수 × 10분`(`service.UltraOrangeMinutesPerUnit`, 쿼리 인자 `duration_minutes`) 연장, 만료됐으면 새 개수와 `NOW() + 개수 × 10분`으로 다시 시작합니다.
4. **조회**: 지도 목록 쿼리(`ListEvents`, `ListEventsByArtist`, `ListEventsByVenue`, `ListFollowingArtistsEventsForMap`, `ListMyActionEvents`의 북마크)는 효과 중이고 종료 전인 이벤트를 날짜 필터와 무관하게 포함하며, 효과 중인 개수 내림차순을 최우선으로 정렬합니다. 참가한 이벤트 조회(`ListMyActionEvents`, `include_ultra_orange = false`)는 제외합니다.
