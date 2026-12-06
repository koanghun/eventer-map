-- 공연장 위치를 OpenStreetMap(Photon/Nominatim)에서 가져오면서 Google Place ID는 더 이상 수집하지 않는다.
-- 기존 값은 삭제되며 down으로 복구되지 않는다(컬럼만 빈 문자열로 재생성).
DROP INDEX IF EXISTS idx_venues_google_map_id;

ALTER TABLE venues DROP COLUMN google_map_id;
