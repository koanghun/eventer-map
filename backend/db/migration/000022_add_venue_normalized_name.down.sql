CREATE INDEX IF NOT EXISTS idx_venues_lower_name_pattern
    ON venues (LOWER(official_name) varchar_pattern_ops);

DROP INDEX IF EXISTS idx_venues_google_map_id;
DROP INDEX IF EXISTS idx_venues_normalized_name;
DROP INDEX IF EXISTS idx_venues_normalized_name_trgm;

ALTER TABLE venues DROP COLUMN IF EXISTS normalized_name;

-- pg_trgm은 다른 객체가 사용할 수 있으므로 제거하지 않는다.
