-- 봇이 이번에 머무는 동안 UO를 쓴 시각. thread_posted_at처럼 다음 출발 때 비워 한 번에 한 번만 쓰게 한다
ALTER TABLE mascot_locations ADD COLUMN ultra_orange_used_at TIMESTAMPTZ;
