-- 봇이 만든 events/artists/venues는 author FK(ON DELETE SET NULL)에 따라 작성자만 비워진다.
DELETE FROM users WHERE id = '00000000-0000-4000-8000-000000000b07';

DROP INDEX IF EXISTS idx_artists_normalized_name;
ALTER TABLE artists DROP COLUMN IF EXISTS normalized_name;

DROP TABLE IF EXISTS event_source_refs;
DROP TABLE IF EXISTS ingest_ai_daily_usage;
DROP TABLE IF EXISTS inbound_emails;
