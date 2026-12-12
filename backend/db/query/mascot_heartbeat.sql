-- name: GetMascot :one
-- 헤더에 표시할 마스코트. 15분 동안 신호가 없으면 활동 중이 아니다
SELECT
    u.display_name,
    COALESCE(u.profile_image_url, '')::text AS profile_image_url,
    (h.seen_at > NOW() - INTERVAL '15 minutes')::boolean AS is_active
FROM mascot_heartbeats h
JOIN users u ON u.id = h.user_id AND u.role = 'BOT' AND NOT u.is_banned
ORDER BY h.seen_at DESC
LIMIT 1;

-- name: UpsertMascotHeartbeat :exec
INSERT INTO mascot_heartbeats (user_id, seen_at) VALUES ($1, NOW())
ON CONFLICT (user_id) DO UPDATE SET seen_at = EXCLUDED.seen_at;
