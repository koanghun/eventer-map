DROP INDEX IF EXISTS idx_events_ultra_orange_expires_at;

ALTER TABLE events
    DROP COLUMN IF EXISTS ultra_orange_expires_at,
    DROP COLUMN IF EXISTS ultra_orange_count;

UPDATE users SET tokens = 0 WHERE tokens < 0;
ALTER TABLE users ADD CONSTRAINT users_tokens_check CHECK (tokens >= 0);
