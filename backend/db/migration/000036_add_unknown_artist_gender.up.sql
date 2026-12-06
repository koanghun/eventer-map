-- 자동 수집(#22)처럼 성별을 알 수 없는 출연자를 위한 UNKNOWN 허용
ALTER TABLE artists
    DROP CONSTRAINT IF EXISTS chk_artists_gender;

ALTER TABLE artists
    ADD CONSTRAINT chk_artists_gender CHECK (gender IN ('MALE', 'FEMALE', 'MIXED', 'UNKNOWN'));
