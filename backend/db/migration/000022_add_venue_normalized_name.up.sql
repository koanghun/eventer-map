-- 공연장 이름 정규화(NFKC + 소문자 + 공백 제거) 값을 저장 컬럼으로 두고 인덱싱한다.
-- 자동완성 부분 일치(LIKE '%q%')와 중복 등록 검사가 매 요청 전체 스캔 + regexp 계산을 하지 않도록 한다.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

ALTER TABLE venues
    ADD COLUMN normalized_name TEXT NOT NULL
    GENERATED ALWAYS AS (
        regexp_replace(LOWER(normalize(official_name, NFKC)), '[[:space:]]+', '', 'g')
    ) STORED;

CREATE INDEX idx_venues_normalized_name_trgm
    ON venues USING gin (normalized_name gin_trgm_ops)
    WHERE status != 'REJECTED';

CREATE INDEX idx_venues_normalized_name
    ON venues (normalized_name)
    WHERE status != 'REJECTED';

CREATE INDEX idx_venues_google_map_id
    ON venues (google_map_id)
    WHERE status != 'REJECTED';

-- LOWER(official_name) 전방 일치 검색은 normalized_name 검색으로 대체되었다.
DROP INDEX IF EXISTS idx_venues_lower_name_pattern;
