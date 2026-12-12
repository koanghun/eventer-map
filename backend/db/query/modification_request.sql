-- name: CreateModificationRequest :one
INSERT INTO modification_requests (entity_type, entity_id, author_id, proposed_data, reason)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetModificationRequest :one
SELECT
    mr.*,
    u.display_name AS author_display_name,
    u.experience AS author_experience,
    COALESCE(u.role = 'ADMIN', false)::bool AS author_is_admin
FROM modification_requests mr
LEFT JOIN users u ON mr.author_id = u.id
WHERE mr.id = $1 LIMIT 1;

-- name: ListModificationRequestsByEntity :many
SELECT
    mr.*,
    u.display_name AS author_display_name,
    u.experience AS author_experience,
    COALESCE(u.role = 'ADMIN', false)::bool AS author_is_admin,
    COALESCE(v.score, 0)::int AS my_trust_score
FROM modification_requests mr
LEFT JOIN users u ON mr.author_id = u.id
LEFT JOIN modification_request_votes v ON v.request_id = mr.id AND v.user_id = @viewer_id::uuid
WHERE mr.entity_type = @entity_type::varchar
  AND mr.entity_id = @entity_id::uuid
  AND (@status::varchar = '' OR mr.status = @status)
ORDER BY mr.created_at DESC;

-- name: DeleteModificationRequest :execrows
DELETE FROM modification_requests
WHERE id = $1;

-- name: UpsertModificationRequestVote :one
-- 새 투표면 inserted = true (기존 투표의 점수 변경이면 false).
INSERT INTO modification_request_votes (user_id, request_id, score)
VALUES ($1, $2, $3)
ON CONFLICT (user_id, request_id)
DO UPDATE SET score = EXCLUDED.score, updated_at = NOW()
RETURNING (xmax = 0)::boolean AS inserted;

-- name: DeleteModificationRequestVote :execrows
DELETE FROM modification_request_votes
WHERE user_id = $1 AND request_id = $2;

-- name: RecalculateModificationRequestTrust :one
UPDATE modification_requests
SET
    trust_score = COALESCE((SELECT SUM(score)::int FROM modification_request_votes WHERE request_id = @id::uuid), 0),
    trust_count = COALESCE((SELECT COUNT(*)::int FROM modification_request_votes WHERE request_id = @id::uuid), 0),
    high_trust_since = CASE
        WHEN status = 'PENDING'
            AND COALESCE((SELECT COUNT(*)::int FROM modification_request_votes WHERE request_id = @id::uuid), 0) >= @min_votes::int
            AND COALESCE((SELECT SUM(score)::int FROM modification_request_votes WHERE request_id = @id::uuid), 0) >= @apply_threshold::int
        THEN COALESCE(high_trust_since, NOW())
        ELSE NULL
    END,
    low_trust_since = CASE
        WHEN status = 'PENDING'
            AND COALESCE((SELECT COUNT(*)::int FROM modification_request_votes WHERE request_id = @id::uuid), 0) >= @min_votes::int
            AND COALESCE((SELECT SUM(score)::int FROM modification_request_votes WHERE request_id = @id::uuid), 0) <= @reject_threshold::int
        THEN COALESCE(low_trust_since, NOW())
        ELSE NULL
    END,
    updated_at = NOW()
WHERE id = @id::uuid
RETURNING *;

-- name: GetEntityCreditScore :one
-- 대상이 이미 삭제됐으면 0을 반환합니다.
SELECT COALESCE(CASE @entity_type::varchar
    WHEN 'EVENT' THEN (SELECT e.credit_score FROM events e WHERE e.id = @entity_id::uuid)
    WHEN 'ARTIST' THEN (SELECT a.credit_score FROM artists a WHERE a.id = @entity_id::uuid)
    WHEN 'VENUE' THEN (SELECT v.credit_score FROM venues v WHERE v.id = @entity_id::uuid)
END, 0)::int AS credit_score;

-- name: ListSustainedHighTrustModificationRequests :many
SELECT * FROM modification_requests
WHERE status = 'PENDING'
  AND high_trust_since IS NOT NULL
  AND high_trust_since <= $1;

-- name: DeleteSustainedLowTrustModificationRequests :many
DELETE FROM modification_requests
WHERE status = 'PENDING'
  AND low_trust_since IS NOT NULL
  AND low_trust_since <= $1
RETURNING *;

-- name: DeleteExpiredModificationRequests :many
DELETE FROM modification_requests
WHERE status = 'PENDING'
  AND created_at <= $1
RETURNING *;
