-- 그룹·프로젝트 출연자를 위한 혼성(MIXED) 허용
ALTER TABLE artists
    DROP CONSTRAINT IF EXISTS chk_artists_gender;

ALTER TABLE artists
    ADD CONSTRAINT chk_artists_gender CHECK (gender IN ('MALE', 'FEMALE', 'MIXED'));
