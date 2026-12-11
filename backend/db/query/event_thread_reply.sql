-- name: CreateEventThreadReply :one
INSERT INTO event_thread_replies (thread_id, author_id, content)
VALUES (@thread_id, @author_id, @content)
RETURNING *;

-- name: GetEventThreadReply :one
SELECT * FROM event_thread_replies
WHERE id = @id
LIMIT 1;

-- name: ListEventThreadReplies :many
-- 오래된 순 → id 순, (created_at, id) 커서 페이지네이션.
-- 조회자와 차단 관계에 있는 작성자의 답글은 제외합니다.
SELECT
    rp.id,
    rp.thread_id,
    rp.author_id,
    rp.content,
    rp.created_at,
    COALESCE(u.display_name, '')::text AS author_display_name,
    COALESCE(u.experience, 0)::int AS author_experience,
    COALESCE(u.role = 'ADMIN', false)::bool AS author_is_admin,
    COALESCE(u.role = 'BOT', false)::bool AS author_is_bot,
    COALESCE(u.profile_image_url, '')::text AS author_profile_image_url
FROM event_thread_replies rp
LEFT JOIN users u ON u.id = rp.author_id
WHERE rp.thread_id = @thread_id
    AND (
        sqlc.narg('cursor_id')::uuid IS NULL
        OR (rp.created_at, rp.id) > (
            sqlc.narg('cursor_created_at')::timestamptz,
            sqlc.narg('cursor_id')::uuid
        )
    )
    AND (
        sqlc.narg('viewer_id')::uuid IS NULL
        OR rp.author_id IS NULL
        OR NOT EXISTS (
            SELECT 1 FROM user_blocks ub
            WHERE (ub.blocker_id = sqlc.narg('viewer_id')::uuid AND ub.blocked_id = rp.author_id)
               OR (ub.blocker_id = rp.author_id AND ub.blocked_id = sqlc.narg('viewer_id')::uuid)
        )
    )
ORDER BY rp.created_at, rp.id
LIMIT @row_limit;

-- name: ListRecentThreadReplyAuthors :many
-- 봇 연속 대화 상한 판정용: 스레드의 최근 답글 작성자 (최신순)
SELECT author_id FROM event_thread_replies
WHERE thread_id = @thread_id
ORDER BY created_at DESC, id DESC
LIMIT @row_limit;

-- name: DeleteEventThreadReply :execrows
DELETE FROM event_thread_replies
WHERE id = @id;

-- name: CountUserThreadRepliesSince :one
SELECT COUNT(*)::int FROM event_thread_replies
WHERE author_id = @author_id AND created_at >= @since;

-- name: FindUsersByDisplayNames :many
-- 멘션 후보 닉네임 중 실제 존재하는 유저
SELECT id, display_name FROM users
WHERE display_name = ANY(@names::text[]);
