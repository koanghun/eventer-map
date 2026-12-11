-- name: InsertUserNotification :execrows
-- 본인 행동이거나 수신자와 행위자가 차단 관계면 만들지 않습니다. 같은 글의 중복 알림은 무시합니다.
INSERT INTO user_notifications (recipient_id, kind, actor_id, thread_id, reply_id)
SELECT
    sqlc.arg('recipient_id')::uuid,
    sqlc.arg('kind')::varchar,
    sqlc.arg('actor_id')::uuid,
    sqlc.arg('thread_id')::uuid,
    sqlc.narg('reply_id')::uuid
WHERE sqlc.arg('recipient_id')::uuid <> sqlc.arg('actor_id')::uuid
    AND NOT EXISTS (
        SELECT 1 FROM user_blocks ub
        WHERE (ub.blocker_id = sqlc.arg('recipient_id')::uuid AND ub.blocked_id = sqlc.arg('actor_id')::uuid)
           OR (ub.blocker_id = sqlc.arg('actor_id')::uuid AND ub.blocked_id = sqlc.arg('recipient_id')::uuid)
    )
ON CONFLICT DO NOTHING;

-- name: UpsertReportNotification :execrows
-- 관리자에게 가는 신고 알림. 모더레이션이므로 차단 관계와 무관하게 만든다.
-- 같은 글에는 알림 하나를 유지하되, 새 신고가 들어오면 최근 신고자로 바꾸고 다시 안 읽음으로 올린다
-- (기각된 글이 다시 신고되거나, 처리 전인 글에 신고가 쌓여도 관리자가 알 수 있게).
INSERT INTO user_notifications (recipient_id, kind, actor_id, thread_id, reply_id)
SELECT
    sqlc.arg('recipient_id')::uuid,
    'REPORT',
    sqlc.arg('actor_id')::uuid,
    sqlc.arg('thread_id')::uuid,
    sqlc.narg('reply_id')::uuid
WHERE sqlc.arg('recipient_id')::uuid <> sqlc.arg('actor_id')::uuid
ON CONFLICT (recipient_id, thread_id, reply_id) WHERE kind = 'REPORT'
DO UPDATE SET actor_id = EXCLUDED.actor_id, created_at = NOW(), read_at = NULL;

-- name: ListUserNotifications :many
-- 최신순. 알림을 만든 뒤 차단한 행위자의 알림은 제외합니다 (신고 알림 REPORT는 제외하지 않음).
SELECT
    n.id,
    n.kind,
    n.actor_id,
    n.thread_id,
    n.reply_id,
    n.created_at,
    n.read_at,
    t.event_id,
    COALESCE(e.title, '')::text AS event_title,
    COALESCE(rp.content, t.content)::text AS content,
    COALESCE(u.display_name, '')::text AS actor_display_name,
    COALESCE(u.experience, 0)::int AS actor_experience,
    COALESCE(u.role = 'ADMIN', false)::bool AS actor_is_admin,
    COALESCE(u.role = 'BOT', false)::bool AS actor_is_bot,
    COALESCE(u.profile_image_url, '')::text AS actor_profile_image_url
FROM user_notifications n
JOIN event_threads t ON t.id = n.thread_id
LEFT JOIN events e ON e.id = t.event_id
LEFT JOIN event_thread_replies rp ON rp.id = n.reply_id
LEFT JOIN users u ON u.id = n.actor_id
WHERE n.recipient_id = @recipient_id
    AND (sqlc.arg('unread_only')::bool = false OR n.read_at IS NULL)
    AND (
        sqlc.narg('cursor_id')::uuid IS NULL
        OR (n.created_at, n.id) < (
            sqlc.narg('cursor_created_at')::timestamptz,
            sqlc.narg('cursor_id')::uuid
        )
    )
    AND (
        n.actor_id IS NULL
        OR n.kind = 'REPORT'
        OR NOT EXISTS (
            SELECT 1 FROM user_blocks ub
            WHERE (ub.blocker_id = n.recipient_id AND ub.blocked_id = n.actor_id)
               OR (ub.blocker_id = n.actor_id AND ub.blocked_id = n.recipient_id)
        )
    )
ORDER BY n.created_at DESC, n.id DESC
LIMIT @row_limit;

-- name: CountUnreadUserNotifications :one
SELECT COUNT(*)::int FROM user_notifications n
WHERE n.recipient_id = @recipient_id
    AND n.read_at IS NULL
    AND (
        n.actor_id IS NULL
        OR n.kind = 'REPORT'
        OR NOT EXISTS (
            SELECT 1 FROM user_blocks ub
            WHERE (ub.blocker_id = n.recipient_id AND ub.blocked_id = n.actor_id)
               OR (ub.blocker_id = n.actor_id AND ub.blocked_id = n.recipient_id)
        )
    );

-- name: MarkUserNotificationsRead :execrows
UPDATE user_notifications
SET read_at = NOW()
WHERE recipient_id = @recipient_id
    AND read_at IS NULL
    AND created_at <= @read_before;
