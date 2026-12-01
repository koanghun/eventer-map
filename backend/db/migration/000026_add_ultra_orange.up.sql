-- UO(울트라 오렌지, 구 토큰): 이미 소모한 양을 회수할 때 잔액이 음수(빚)로 남도록 허용합니다.
-- (참가 → 사용 → 참가 취소 → 재참가 반복으로 무한 획득하는 것을 막기 위함)
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_tokens_check;

-- 이벤트 UO 효과: 만료 전에는 개수가 누적되고 1개당 일정 시간(서비스 상수)씩 만료가 연장됩니다.
-- 만료(ultra_orange_expires_at <= NOW()) 후에는 효과가 없는 것으로 간주합니다.
ALTER TABLE events
    ADD COLUMN ultra_orange_count INTEGER NOT NULL DEFAULT 0 CHECK (ultra_orange_count >= 0),
    ADD COLUMN ultra_orange_expires_at TIMESTAMPTZ;

-- 효과 중인 이벤트는 검색 기간과 무관하게 조회되므로 만료 시각 부분 인덱스를 둡니다.
CREATE INDEX idx_events_ultra_orange_expires_at
ON events (ultra_orange_expires_at)
WHERE ultra_orange_expires_at IS NOT NULL;
