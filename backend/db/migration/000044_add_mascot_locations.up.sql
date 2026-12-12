-- 마스코트 봇의 지도 위 이동. 현재 위치는 저장하지 않고 출발지·목적지·시각에서 계산한다.
-- 이벤트가 지워져도 다음 이동의 출발지가 남도록 목적지 좌표를 따로 둔다
CREATE TABLE mascot_locations (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    event_id UUID REFERENCES events(id) ON DELETE SET NULL,
    from_latitude DOUBLE PRECISION NOT NULL,
    from_longitude DOUBLE PRECISION NOT NULL,
    to_latitude DOUBLE PRECISION NOT NULL,
    to_longitude DOUBLE PRECISION NOT NULL,
    departed_at TIMESTAMPTZ NOT NULL,
    arrives_at TIMESTAMPTZ NOT NULL,
    -- 이번에 머무는 동안 스레드를 쓴 시각. 글을 지워도 남아 한 번에 1개만 쓰게 한다
    thread_posted_at TIMESTAMPTZ,
    CONSTRAINT chk_mascot_locations_travel CHECK (arrives_at > departed_at)
);
CREATE INDEX idx_mascot_locations_event ON mascot_locations (event_id);
