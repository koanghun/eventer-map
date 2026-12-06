ALTER TABLE venues ADD COLUMN google_map_id VARCHAR NOT NULL DEFAULT '';
ALTER TABLE venues ALTER COLUMN google_map_id DROP DEFAULT;

CREATE INDEX idx_venues_google_map_id
    ON venues (google_map_id)
    WHERE status != 'REJECTED';
