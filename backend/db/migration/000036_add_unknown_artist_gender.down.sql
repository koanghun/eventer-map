-- UNKNOWN 행이 남아 있으면 의도적으로 실패한다 (데이터 손실 방지)
ALTER TABLE artists
    DROP CONSTRAINT IF EXISTS chk_artists_gender;

ALTER TABLE artists
    ADD CONSTRAINT chk_artists_gender CHECK (gender IN ('MALE', 'FEMALE', 'MIXED'));
