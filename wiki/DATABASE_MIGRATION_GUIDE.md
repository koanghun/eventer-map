# 🗄️ Database Migration Guide

[⬅️ 홈으로 돌아가기](./Home.md) | [관련 문서: DB 테이블 스키마 명세](./DATABASE_SCHEMA.md) | [관련 문서: SQLC 가이드](./SQLC_GUIDE.md)

Eventer Map 백엔드는 Go 생태계의 표준 도구인 [`golang-migrate/migrate`](https://github.com/golang-migrate/migrate)를 사용하여 데이터베이스 스키마와 마이그레이션을 관리합니다.

이 문서는 로컬 개발 및 프로덕션 환경에서 DB 스키마를 초기화하고 버전을 관리하는 방법을 설명합니다.

---

## 1. 🚀 Makefile을 통한 간편 실행 (권장)

`backend/Makefile`에 마이그레이션 명령어가 정의되어 있어 별도의 전역 바이너리 설치 없이도 `backend/.env`의 `DATABASE_URL`을 읽어 바로 실행할 수 있습니다. `migrateup`/`migratedown`은 실행 전에 암호화된 `pre-migrate` 스냅샷을 S3에 올리며, 스냅샷이 실패하면 마이그레이션을 시작하지 않습니다 (개발 PC 준비: [AWS_DEPLOYMENT_GUIDE.md §4.5 "마이그레이션 전 스냅샷"](./AWS_DEPLOYMENT_GUIDE.md)).

> [!IMPORTANT]
> **운영 DB 순서: 마이그레이션 → 배포.** sqlc가 생성하는 쿼리는 컬럼을 명시적으로 나열하므로, 새 컬럼을 읽는 백엔드가 마이그레이션보다 먼저 배포되면 해당 테이블 조회가 전부 실패합니다.
>
> 1. `make migrateversion` — `DATABASE_URL`이 운영 DB를 가리키고 버전이 새 마이그레이션 직전인지 확인
> 2. `make migrateup` — 로그에 `backup OK`와 `uploaded s3://.../pre-migrate/...` 경로가 찍히고 에러 없이 끝나는지 확인 (경로는 복구용으로 기록)
> 3. `make migrateversion` — 새 번호이고 `dirty`가 아닌지 확인
> 4. 푸시 → `main` PR → 머지(배포)

```bash
cd backend

# 미적용 마이그레이션 모두 적용 (Up)
make migrateup

# 마이그레이션 롤백 (Down)
make migratedown

# 현재 마이그레이션 버전 확인
make migrateversion
```

---

## 2. 🗂️ 마이그레이션 파일 구조 및 이력

DB의 스키마 변경 사항은 `backend/db/migration/` 폴더 안의 `.sql` 파일들로 관리됩니다.
새로운 테이블이나 컬럼, 인덱스를 추가할 때는 **이미 적용된 기존 파일을 절대 수정하지 않고** 새로운 시퀀스 번호의 마이그레이션 파일(`.up.sql`, `.down.sql`)을 생성합니다.

### 현재 마이그레이션 버전 이력 (`000001` ~ `000024`)

| 버전 | 파일명 | 주요 변경 내용 |
| :---: | :--- | :--- |
| `000001` | `000001_init_schema` | 초기 테이블 생성 (`users`, `artists`, `venues`, `events`, `event_artists`, `event_threads` 등) |
| `000002` | `000002_add_nickname_unique` | `users.display_name` 고유(UNIQUE) 제약조건 추가 |
| `000003` | `000003_add_email_verification` | 이메일 인증 코드 테이블 및 컬럼 추가 |
| `000004` | `000004_add_event_user_actions` | 유저의 이벤트 체크(`1`) / 참가(`2`) 상태 테이블 생성 |
| `000005` | `000005_add_user_social` | 유저 간 팔로우(`user_follows`) 및 차단(`user_blocks`) 테이블 생성 |
| `000006` | `000006_add_artist_follows` | 아티스트 팔로우(`user_artist_follows`) 테이블 및 `users.last_artist_feed_checked_at` 추가 |
| `000007` | `000007_add_daily_visits` | 일일 방문자 수 집계(`daily_visits`) 테이블 생성 |
| `000008` | `000008_add_roles_and_ratings` | 유저 권한(`role: USER/ADMIN`) 및 아티스트/공연장 평점 테이블 추가 |
| `000009` | `000009_add_credit_scores` | 아티스트/공연장 자동 승인을 위한 신용점수(`credit_score`, `credit_count`) 추가 |
| `000010` | `000010_add_event_performance_indexes` | 이벤트 날짜/공연장 복합 조회 성능 인덱스 추가 |
| `000011` | `000011_add_venue_lower_name_pattern_index` | 공연장 자동완성 전방 일치 검색용 인덱스 (`LOWER(official_name) varchar_pattern_ops`) |
| `000012` | `000012_add_artist_lower_name_pattern_index` | 출연자 자동완성 전방 일치 검색용 인덱스 (`LOWER(official_name) varchar_pattern_ops`, `hiragana varchar_pattern_ops`) |
| `000013` | `000013_remove_artist_dates_and_restrict_gender` | `artists` 테이블에서 `birth_date`, `debut_date` 제거 및 `gender IN ('MALE', 'FEMALE')` 제약조건 적용 |
| `000014` | `000014_add_artist_disambiguation` | 동명이인 출연자 구분을 위한 `artists.disambiguation VARCHAR(100)` 컬럼 추가 |
| `000015` | `000015_cleanup_schema_and_indexes` | 미사용 이력 테이블(`event_histories`, `history_reports`), `events.poster_image_url`, 자체 신용평가(`user_artist_ratings`, `user_venue_ratings`, `credit_score`, `credit_count`) 및 중복 인덱스 3종 제거, 아티스트/공연장 평점 캐시 일원화 |
| `000016` | `000016_enhance_event_threads` | 이벤트 스레드 추천순 복합 커서 랭킹 인덱스(`idx_event_threads_event_ranking`), 외래키 인덱스 2종, 본문 글자수(1~1,000자) 및 추천수 음수 방지 제약조건 추가 |
| `000017` | `000017_add_verification_attempts` | `verification_tokens.attempts` (시도 횟수 제한) 컬럼 추가 및 Google 계정 `is_email_verified = true` 일괄 보정 |
| `000018` | `000018_add_x_oauth` | X OAuth 2.0 지원을 위한 `users.x_id` (`UNIQUE`), `users.x_username` 컬럼 추가 |
| `000019` | `000019_add_event_user_actions_user_status_index` | 유저별 북마크(`status=1`)·참가(`status=2`) 이벤트 맵 필터 조회 최적화용 복합 인덱스(`idx_event_user_actions_user_status_event`) 추가 |
| `000020` | `000020_add_artist_notification_indexes_and_default` | `users.last_artist_feed_checked_at` 기본값 `NOW()` 변경 및 기존 `'1970-01-01'` 행 보정, 신규 이벤트 알림 조회용 부분 인덱스(`idx_events_active_created_at`) 추가 |
| `000021` | `000021_add_credit_scores_and_modification_requests` | `events`·`artists`·`venues` 신용 점수·지속 타이머 컬럼 및 `PENDING` 부분 인덱스 3종 추가, 엔티티 신용 투표 테이블 3종(`event_credit_votes`, `artist_credit_votes`, `venue_credit_votes`)과 수정 요청·신뢰 투표 테이블 2종(`modification_requests`, `modification_request_votes`) 생성 |
| `000023` | `000023_add_user_points` | 유저 포인트: `users.experience`·`users.tokens` (`INTEGER ≥ 0`) 추가, 지급 원장 `user_point_ledger` (`PK(user_id, action, target_id)`, `idx_user_point_ledger_action_target`) 생성. 소급 지급 없음 |
| `000024` | `000024_add_mixed_artist_gender` | `artists.gender` 제약조건에 `MIXED`(혼성) 추가. `MIXED` 행이 있으면 롤백(down)은 의도적으로 실패 |
| `000026` | `000026_add_ultra_orange` | UO(울트라 오렌지): `users_tokens_check` 제거(회수 시 음수 잔액 허용), `events.ultra_orange_count`(`INTEGER ≥ 0`)·`events.ultra_orange_expires_at` 추가, 부분 인덱스 `idx_events_ultra_orange_expires_at` 생성. 롤백(down) 시 음수 잔액을 0으로 보정한 뒤 제약조건 복원 |
| `000027` | `000027_add_event_type` | `events.event_type`(`VARCHAR NOT NULL DEFAULT 'SINGLE'`, `CHECK IN ('SINGLE','PERIOD')`) 추가. 기존 행은 모두 `SINGLE`. 롤백(down) 시 컬럼 제거 |
| `000028` | `000028_add_user_token_version` | `users.token_version`(`INTEGER NOT NULL DEFAULT 0`) 추가: Refresh Token 서버측 무효화(로그아웃·비밀번호 변경). 롤백(down) 시 컬럼 제거 |
| `000029` | `000029_backfill_google_email_nicknames` | 이메일이 그대로 닉네임이던 Google 가입 계정의 `display_name`을 `user_xxxxxxxx`로 일괄 변경(이메일 공개 방지). 롤백(down)은 의도적으로 no-op (이메일 재노출 방지) |
| `000030` | `000030_add_auth_rate_limits` | 무차별 대입 방어: `users.failed_login_attempts`·`users.login_locked_until`(로그인 10회 실패 시 15분 잠금), `verification_tokens.send_count`·`send_window_started_at`(이메일당 시간당 코드 5회). 롤백(down) 시 컬럼 제거 |
| `000031` | `000031_normalize_emails` | `users.email`을 공백 제거·소문자로 정규화하고 `CHECK` 제약 추가(`verification_tokens.email` 동일, 비정규 인증 코드는 삭제). **대소문자만 다른 중복 계정이 있으면 전체가 중단**(`users_email_key`, `dirty`)되므로 적용 직전 `SELECT lower(trim(email)), count(*) FROM users WHERE email IS NOT NULL GROUP BY 1 HAVING count(*) > 1;`로 0건을 확인. **반드시 migrate 직후 배포**: 코드를 먼저 배포하면 소문자 조회가 기존 대소문자 혼합 계정을 찾지 못해 같은 이메일의 새 계정이 생기고 이 마이그레이션이 중단됨(migrate 먼저면 구 코드의 대소문자 혼합 가입만 `CHECK` 위반 500으로 안전하게 실패). 롤백(down)은 제약만 제거(이메일은 소문자 유지) |
| `000032` | `000032_add_refresh_tokens` | Refresh Token 회전·재사용 탐지용 `refresh_tokens` 테이블(`jti`, `user_id` FK `ON DELETE CASCADE`, `expires_at`, `used_at`) 추가. **반드시 migrate 후 배포**: 새 코드는 로그인·갱신마다 이 테이블에 기록하므로 테이블이 없으면 로그인이 `500`. 롤백(down)은 테이블 삭제(이후 구 코드는 `jti`를 무시하고 동작) |
| `000033` | `000033_move_profile_images_behind_cloudfront` | 미디어 버킷 비공개화에 맞춰 `artists.profile_image_url`과 `modification_requests.proposed_data.profileImageUrl`의 S3 직접 URL(`https://<bucket>.s3.<region>.amazonaws.com/artists/profiles/<key>`)을 같은 출처 경로 `/artists/profiles/<key>`로 백필(쿼리스트링 제거, 외부 URL은 유지, 재실행해도 결과 동일). **migrate 후 배포 권장**: 배포가 먼저면 백필 전까지 기존 이미지가 403으로 깨짐. 롤백(down)은 no-op(원래 버킷 호스트를 기록하지 않음; 되돌리려면 pre-migrate 스냅샷에서 복원) |
| `000034` | `000034_add_event_category` | `events.category`(`VARCHAR NOT NULL DEFAULT 'OTHER'`, `CHECK IN ('LIVE','EXHIBITION','POPUP_STORE','FAN_MEETING','TALK_SHOW','FESTIVAL','READING','MUSICAL','PLAY','OTHER')`)와 `idx_events_category_end_time (category, end_time)` 추가. 기존 행은 모두 `OTHER`. 롤백(down) 시 인덱스·컬럼 제거 |
| `000035` | `000035_add_mail_ingest` | 메일 자동 수집(#22): `inbound_emails`(처리 기록, `message_id UNIQUE`, 시도 횟수 `attempts`), `ingest_ai_daily_usage`(일일 AI 사용량), `event_source_refs`(`(source, external_id)` PK, `event_id ON DELETE SET NULL`), `artists.normalized_name` 생성 컬럼 + `idx_artists_normalized_name`, 봇 사용자(`00000000-0000-4000-8000-000000000b07`, `Eventer Bot`) 추가. `display_name`이 UNIQUE라 같은 이름의 사용자가 이미 있으면 실패함. 롤백(down) 시 봇 삭제(작성 엔티티는 author FK에 따라 작성자만 NULL) 후 컬럼·테이블 제거 |
| `000036` | `000036_add_unknown_artist_gender` | `artists.gender` CHECK에 `UNKNOWN` 추가. 롤백(down)은 `UNKNOWN` 행이 남아 있으면 의도적으로 실패(데이터 손실 방지) |
| `000037` | `000037_drop_mail_ingest` | 메일 자동 수집(#22) 계획 파기로 `000035`의 봇 사용자, `artists.normalized_name`·`idx_artists_normalized_name`, `event_source_refs`·`ingest_ai_daily_usage`·`inbound_emails` 제거(수집은 운영된 적 없음). `000036`의 `UNKNOWN` 성별은 유지. 롤백(down)은 `000035` 스키마와 봇 사용자를 다시 생성 |
| `000038` | `000038_drop_venue_google_map_id` | 미사용 `venues.google_map_id`와 `idx_venues_google_map_id` 제거(공연장 위치는 OpenStreetMap 사용, 중복 검사는 정규화된 이름만). 롤백(down)은 컬럼을 빈 문자열로 다시 만들고 인덱스를 재생성하지만 삭제된 값은 복구되지 않음 |
| `000039` | `000039_add_venue_english_name` | 영문 검색(#54)용 `venues.english_name`(`VARCHAR NULL`)과 같은 규칙(NFKC·소문자·공백 제거)의 생성 컬럼 `normalized_english_name`, 부분 일치용 `idx_venues_normalized_english_name_trgm`(GIN trigram, `status != 'REJECTED'`) 추가. 기존 공연장은 `NULL`(수정 요청으로 채움). 롤백(down)은 인덱스와 두 컬럼을 삭제 |
| `000040` | `000040_drop_user_point_ledger` | 포인트 원장 `user_point_ledger` 삭제(이후 지급·회수는 원본 행 기준). 삭제 전에 원본 행(작성 콘텐츠, 참가, 평가, 크레딧·신뢰 투표, 추천) 중 원장에 지급 기록이 없는 것(`000023` 이전 데이터)의 포인트를 경험치·UO에 소급 지급. **반드시 migrate 먼저, 직후 배포**: migrate 후 배포 전까지는 구 코드가 원장에 쓰려다 포인트가 걸린 요청이 500. 반대로 배포를 먼저 하면 그 사이 새 코드가 만든 원본 행은 원장 기록이 없어 이 마이그레이션이 한 번 더 소급 지급함(이중 지급). 롤백(down)은 원장을 다시 만들고 현재 원본 행을 모두 지급된 것으로 채우지만, 소급 지급한 잔액은 되돌리지 않음 |
| `000041` | `000041_add_thread_replies_and_notifications` | 스레드 답글 `event_thread_replies`(깊이 1단, 1~1,000자)와 답글·멘션 알림 `user_notifications`(`kind` `THREAD_REPLY`/`MENTION`, `UNIQUE NULLS NOT DISTINCT (recipient_id, thread_id, reply_id)`, Postgres 15+) 및 인덱스 추가. 새 테이블만 만들므로 배포 전 migrate 필요(구 코드는 영향 없음). 롤백(down)은 두 테이블 삭제(답글·알림 데이터 소실) |
| `000042` | `000042_add_content_reports` | 스레드·답글 신고 `content_reports`(`target_kind` `THREAD`/`REPLY`, 사유 5종, 메모 500자, 상태 `OPEN`/`RESOLVED`/`DISMISSED`, 신고 당시 본문 사본, 대상·신고자·처리자 FK는 `ON DELETE SET NULL`)와 인덱스 추가. 같은 유저의 중복 신고는 부분 UNIQUE 인덱스 `uq_content_reports_thread`/`_reply`로 막음. `user_notifications.kind`에 `REPORT`를 추가하고, 고유 제약 `uq_user_notifications_source`를 부분 UNIQUE 인덱스 두 개(`uq_user_notifications_source` `WHERE kind <> 'REPORT'`, `uq_user_notifications_report` `WHERE kind = 'REPORT'`)로 바꿔 기존 답글·멘션 규칙은 그대로 둠. 배포 전 migrate 필요(구 코드는 영향 없음). 롤백(down)은 `REPORT` 알림을 지우고 원래 고유 제약·`kind` CHECK를 되돌린 뒤 `content_reports` 삭제(신고 데이터 소실) |
| `000043` | `000043_add_user_profile_image` | 유저 프로필 사진(#75)용 `users.profile_image_url TEXT NULL` 추가. 새 코드의 스레드·답글·알림·신고·유저 쿼리가 이 컬럼을 읽으므로 **백엔드 배포 전 migrate 필요**(구 코드는 sqlc가 컬럼을 명시하므로 영향 없음). 롤백(down)은 컬럼 삭제(등록된 사진 URL 소실, S3 객체는 남음) |
| `000044` | `000044_add_mascot_locations` | 마스코트 봇의 지도 위 이동(#93) `mascot_locations`(출발지·목적지 좌표, 출발·도착 시각, 스레드 작성 시각, 이벤트 `ON DELETE SET NULL`) 추가. 새 코드의 봇 스레드 작성과 `/mascot/*`가 이 테이블을 읽으므로 **백엔드 배포 전 migrate 필요**(구 코드는 영향 없음). 롤백(down)은 테이블 삭제(마스코트 위치 소실, 다음 출발은 도쿄역부터). 새 코드가 배포된 채로 롤백하면 봇 스레드 작성과 `/mascot/*`가 500이므로 백엔드를 먼저 되돌림 |
| `000045` | `000045_add_mascot_heartbeats` | 헤더의 마스코트 상태(#94)용 `mascot_heartbeats`(봇 계정, 마지막 신호 시각) 추가. 새 코드의 `GET /mascot/location`과 `PUT /mascot/heartbeat`가 이 테이블을 읽고 쓰므로 **백엔드 배포 전 migrate 필요**(구 코드는 영향 없음). 롤백(down)은 테이블 삭제(봇이 다시 신호를 보내면 복구됨). 테이블이 없는 채로 새 코드가 돌면 헤더 상태만 나오지 않고 `PUT /mascot/heartbeat`가 500이 되며, 지도와 봇 이동은 그대로 동작 |
| `000046` | `000046_add_mascot_ultra_orange` | 봇의 UO 사용(#95)용 `mascot_locations.ultra_orange_used_at TIMESTAMPTZ NULL` 추가. 새 코드의 봇 스레드 작성·출발·UO 사용이 이 컬럼을 읽으므로 **백엔드 배포 전 migrate 필요**(구 코드는 sqlc가 컬럼을 명시하므로 영향 없음). 롤백(down)은 컬럼 삭제(이번에 머무는 동안 UO를 썼는지만 소실). 새 코드가 배포된 채로 롤백하면 봇의 스레드 작성·출발·UO 사용이 500이므로 백엔드를 먼저 되돌림 |

### 새 마이그레이션 파일 생성 명령어
```bash
migrate create -ext sql -dir backend/db/migration -seq <변경_설명>
```

---

## 3. ⚙️ Migrate CLI 직접 실행 (Up / Down)

`migrate` CLI가 설치된 환경에서는 아래와 같이 직접 실행할 수도 있습니다.

```bash
# 스키마 적용 (Migration UP)
migrate -path backend/db/migration -database "$DATABASE_URL" up

# 스키마 1단계 롤백 (Migration DOWN)
migrate -path backend/db/migration -database "$DATABASE_URL" down 1
```

---

## 4. 💡 문제 해결 (Troubleshooting)

> [!WARNING]
> **Dirty Database Error 해결법**
>
> 마이그레이션을 실행하다가 SQL 문법 오류 등으로 인해 실패하면 데이터베이스가 `dirty` 상태로 잠기게 됩니다.
>
> **해결 방법:**
> 1. DB 툴이나 `psql`로 접속하여 실패한 변경사항을 수동으로 정리합니다.
> 2. 터미널에서 `force` 명령어를 사용하여 직전 정상 버전 번호로 강제 복구합니다.
> ```bash
> migrate -path backend/db/migration -database "$DATABASE_URL" force [직전_정상_버전_번호]
> ```
> 3. SQL 스크립트의 오류를 수정한 후 다시 `make migrateup`을 실행합니다.
