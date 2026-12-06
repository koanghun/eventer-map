-- 메일 기반 자동 수집(#22) 계획 파기: 000035에서 추가한 수집 테이블, 출연자 정규화 컬럼, 봇 사용자를 제거한다.
-- 수집 기능은 운영된 적이 없어 지워지는 데이터는 없다(봇이 작성한 엔티티가 있으면 author FK에 따라 작성자만 NULL).
DELETE FROM users WHERE id = '00000000-0000-4000-8000-000000000b07';

DROP INDEX IF EXISTS idx_artists_normalized_name;
ALTER TABLE artists DROP COLUMN IF EXISTS normalized_name;

DROP TABLE IF EXISTS event_source_refs;
DROP TABLE IF EXISTS ingest_ai_daily_usage;
DROP TABLE IF EXISTS inbound_emails;
