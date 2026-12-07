DROP INDEX IF EXISTS idx_venues_normalized_english_name_trgm;

ALTER TABLE venues
    DROP COLUMN IF EXISTS normalized_english_name,
    DROP COLUMN IF EXISTS english_name;
