-- 일본어 이름만 있는 공연장(東京ドーム)을 영문("tokyo dome")으로도 검색할 수 있도록 영문명을 둔다.
-- 정규화 규칙은 normalized_name(000022)과 같고, english_name이 NULL이면 정규화 값도 NULL이다.
ALTER TABLE venues
    ADD COLUMN english_name VARCHAR,
    ADD COLUMN normalized_english_name TEXT
    GENERATED ALWAYS AS (
        regexp_replace(LOWER(normalize(english_name, NFKC)), '[[:space:]]+', '', 'g')
    ) STORED;

CREATE INDEX idx_venues_normalized_english_name_trgm
    ON venues USING gin (normalized_english_name gin_trgm_ops)
    WHERE status != 'REJECTED';
