-- name: CreateContentReport :one
INSERT INTO content_reports (reporter_id, target_kind, thread_id, reply_id, target_author_id, target_content, reason, note)
VALUES (@reporter_id, @target_kind, @thread_id, sqlc.narg('reply_id'), sqlc.narg('target_author_id'), @target_content, @reason, @note)
RETURNING *;

-- name: CountUserContentReportsSince :one
-- 봇 24시간 신고 수 집계
SELECT COUNT(*)::int FROM content_reports
WHERE reporter_id = @reporter_id AND created_at >= @since;

-- name: ListActiveAdminIDs :many
-- 신고 알림 수신자
SELECT id FROM users
WHERE role = 'ADMIN' AND is_banned = false
ORDER BY id;

-- name: ListContentReports :many
-- 상태별 최신순, (created_at, id) 커서 페이지네이션. 대상 글이 지워지면 이벤트 정보는 비어 있다.
SELECT
    cr.id,
    cr.target_kind,
    cr.thread_id,
    cr.reply_id,
    cr.target_author_id,
    cr.target_content,
    cr.reason,
    cr.note,
    cr.status,
    cr.created_at,
    cr.resolved_at,
    cr.reporter_id,
    t.event_id,
    COALESCE(e.title, '')::text AS event_title,
    COALESCE(rep.display_name, '')::text AS reporter_display_name,
    COALESCE(rep.experience, 0)::int AS reporter_experience,
    COALESCE(rep.role = 'ADMIN', false)::bool AS reporter_is_admin,
    COALESCE(rep.role = 'BOT', false)::bool AS reporter_is_bot,
    COALESCE(rep.profile_image_url, '')::text AS reporter_profile_image_url,
    COALESCE(au.display_name, '')::text AS target_author_display_name,
    COALESCE(au.experience, 0)::int AS target_author_experience,
    COALESCE(au.role = 'ADMIN', false)::bool AS target_author_is_admin,
    COALESCE(au.role = 'BOT', false)::bool AS target_author_is_bot,
    COALESCE(au.profile_image_url, '')::text AS target_author_profile_image_url
FROM content_reports cr
LEFT JOIN event_threads t ON t.id = cr.thread_id
LEFT JOIN events e ON e.id = t.event_id
LEFT JOIN users rep ON rep.id = cr.reporter_id
LEFT JOIN users au ON au.id = cr.target_author_id
WHERE cr.status = @status
    AND (
        sqlc.narg('cursor_id')::uuid IS NULL
        OR (cr.created_at, cr.id) < (
            sqlc.narg('cursor_created_at')::timestamptz,
            sqlc.narg('cursor_id')::uuid
        )
    )
ORDER BY cr.created_at DESC, cr.id DESC
LIMIT @row_limit;

-- name: DismissContentReport :execrows
UPDATE content_reports
SET status = 'DISMISSED', resolved_by = @resolved_by, resolved_at = NOW()
WHERE id = @id AND status = 'OPEN';

-- name: ResolveThreadContentReports :execrows
-- 스레드가 지워질 때: 그 스레드와 답글들에 걸린 미처리 신고를 처리됨으로
UPDATE content_reports
SET status = 'RESOLVED', resolved_by = @resolved_by, resolved_at = NOW()
WHERE thread_id = @thread_id AND status = 'OPEN';

-- name: ResolveReplyContentReports :execrows
UPDATE content_reports
SET status = 'RESOLVED', resolved_by = @resolved_by, resolved_at = NOW()
WHERE reply_id = @reply_id AND status = 'OPEN';
