-- name: GetMascotLocation :one
-- 지도에 표시할 마스코트 위치. 이벤트가 끝났거나 비공개면 이벤트 정보를 비우고, 도착 후 24시간이 지났으면 숨긴다
SELECT
    m.from_latitude, m.from_longitude, m.to_latitude, m.to_longitude, m.departed_at, m.arrives_at,
    u.display_name,
    COALESCE(u.profile_image_url, '')::text AS profile_image_url,
    e.id AS event_id,
    COALESCE(e.title, '')::text AS event_title
FROM mascot_locations m
JOIN users u ON u.id = m.user_id AND u.role = 'BOT' AND NOT u.is_banned
LEFT JOIN events e ON e.id = m.event_id AND e.status = 'APPROVED' AND e.end_time > NOW()
WHERE e.id IS NOT NULL OR m.arrives_at > NOW() - INTERVAL '24 hours'
ORDER BY m.departed_at DESC
LIMIT 1;

-- name: GetMascotLocationForUpdate :one
SELECT * FROM mascot_locations
WHERE user_id = $1 FOR UPDATE;

-- name: UpsertMascotLocation :exec
INSERT INTO mascot_locations (
    user_id, event_id, from_latitude, from_longitude, to_latitude, to_longitude, departed_at, arrives_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (user_id) DO UPDATE SET
    event_id = EXCLUDED.event_id,
    from_latitude = EXCLUDED.from_latitude,
    from_longitude = EXCLUDED.from_longitude,
    to_latitude = EXCLUDED.to_latitude,
    to_longitude = EXCLUDED.to_longitude,
    departed_at = EXCLUDED.departed_at,
    arrives_at = EXCLUDED.arrives_at,
    thread_posted_at = NULL,
    ultra_orange_used_at = NULL;

-- name: MarkMascotThreadPosted :exec
UPDATE mascot_locations SET thread_posted_at = NOW()
WHERE user_id = $1;

-- name: MarkMascotUltraOrangeUsed :exec
UPDATE mascot_locations SET ultra_orange_used_at = NOW()
WHERE user_id = $1;

-- name: LockMascotLocationsByEvent :exec
-- 이벤트를 지우기 전에 호출한다. 봇은 위치 → 이벤트 순서로 잠그는데, 삭제는 FK(SET NULL) 때문에 반대로 잠가 교착될 수 있다
SELECT user_id FROM mascot_locations
WHERE event_id = sqlc.arg('event_id')::uuid FOR UPDATE;
