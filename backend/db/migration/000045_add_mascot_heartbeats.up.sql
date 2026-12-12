-- 마스코트 봇이 켜져 있다는 마지막 신호. 출발한 적이 없는 봇도 신호를 남기므로 mascot_locations와 따로 둔다
CREATE TABLE mascot_heartbeats (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    seen_at TIMESTAMPTZ NOT NULL
);
