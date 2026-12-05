DROP INDEX IF EXISTS idx_events_category_end_time;
ALTER TABLE events DROP COLUMN IF EXISTS category;
