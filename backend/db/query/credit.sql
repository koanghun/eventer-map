-- Event Credit Votes
-- name: UpsertEventCreditVote :one
-- 새 투표면 inserted = true (기존 투표의 점수 변경이면 false).
INSERT INTO event_credit_votes (user_id, event_id, score)
VALUES ($1, $2, $3)
ON CONFLICT (user_id, event_id)
DO UPDATE SET score = EXCLUDED.score, updated_at = NOW()
RETURNING (xmax = 0)::boolean AS inserted;

-- name: DeleteEventCreditVote :execrows
DELETE FROM event_credit_votes
WHERE user_id = $1 AND event_id = $2;

-- name: GetUserEventCreditVote :one
SELECT score FROM event_credit_votes
WHERE user_id = $1 AND event_id = $2 LIMIT 1;

-- name: RecalculateEventCredit :one
UPDATE events
SET
    credit_score = COALESCE((SELECT SUM(score)::int FROM event_credit_votes WHERE event_id = @id::uuid), 0),
    credit_count = COALESCE((SELECT COUNT(*)::int FROM event_credit_votes WHERE event_id = @id::uuid), 0),
    high_credit_since = CASE
        WHEN status = 'PENDING'
            AND COALESCE((SELECT COUNT(*)::int FROM event_credit_votes WHERE event_id = @id::uuid), 0) >= @min_votes::int
            AND COALESCE((SELECT SUM(score)::int FROM event_credit_votes WHERE event_id = @id::uuid), 0) >= @promote_threshold::int
        THEN COALESCE(high_credit_since, NOW())
        ELSE NULL
    END,
    low_credit_since = CASE
        WHEN status = 'PENDING'
            AND COALESCE((SELECT COUNT(*)::int FROM event_credit_votes WHERE event_id = @id::uuid), 0) >= @min_votes::int
            AND COALESCE((SELECT SUM(score)::int FROM event_credit_votes WHERE event_id = @id::uuid), 0) <= @delete_threshold::int
        THEN COALESCE(low_credit_since, NOW())
        ELSE NULL
    END,
    updated_at = NOW()
WHERE id = @id::uuid
RETURNING id, status, credit_score, credit_count, high_credit_since, low_credit_since;

-- Artist Credit Votes
-- name: UpsertArtistCreditVote :one
-- 새 투표면 inserted = true (기존 투표의 점수 변경이면 false).
INSERT INTO artist_credit_votes (user_id, artist_id, score)
VALUES ($1, $2, $3)
ON CONFLICT (user_id, artist_id)
DO UPDATE SET score = EXCLUDED.score, updated_at = NOW()
RETURNING (xmax = 0)::boolean AS inserted;

-- name: DeleteArtistCreditVote :execrows
DELETE FROM artist_credit_votes
WHERE user_id = $1 AND artist_id = $2;

-- name: GetUserArtistCreditVote :one
SELECT score FROM artist_credit_votes
WHERE user_id = $1 AND artist_id = $2 LIMIT 1;

-- name: RecalculateArtistCredit :one
UPDATE artists
SET
    credit_score = COALESCE((SELECT SUM(score)::int FROM artist_credit_votes WHERE artist_id = @id::uuid), 0),
    credit_count = COALESCE((SELECT COUNT(*)::int FROM artist_credit_votes WHERE artist_id = @id::uuid), 0),
    high_credit_since = CASE
        WHEN status = 'PENDING'
            AND COALESCE((SELECT COUNT(*)::int FROM artist_credit_votes WHERE artist_id = @id::uuid), 0) >= @min_votes::int
            AND COALESCE((SELECT SUM(score)::int FROM artist_credit_votes WHERE artist_id = @id::uuid), 0) >= @promote_threshold::int
        THEN COALESCE(high_credit_since, NOW())
        ELSE NULL
    END,
    low_credit_since = CASE
        WHEN status = 'PENDING'
            AND COALESCE((SELECT COUNT(*)::int FROM artist_credit_votes WHERE artist_id = @id::uuid), 0) >= @min_votes::int
            AND COALESCE((SELECT SUM(score)::int FROM artist_credit_votes WHERE artist_id = @id::uuid), 0) <= @delete_threshold::int
        THEN COALESCE(low_credit_since, NOW())
        ELSE NULL
    END,
    updated_at = NOW()
WHERE id = @id::uuid
RETURNING id, status, credit_score, credit_count, high_credit_since, low_credit_since;

-- Venue Credit Votes
-- name: UpsertVenueCreditVote :one
-- 새 투표면 inserted = true (기존 투표의 점수 변경이면 false).
INSERT INTO venue_credit_votes (user_id, venue_id, score)
VALUES ($1, $2, $3)
ON CONFLICT (user_id, venue_id)
DO UPDATE SET score = EXCLUDED.score, updated_at = NOW()
RETURNING (xmax = 0)::boolean AS inserted;

-- name: DeleteVenueCreditVote :execrows
DELETE FROM venue_credit_votes
WHERE user_id = $1 AND venue_id = $2;

-- name: GetUserVenueCreditVote :one
SELECT score FROM venue_credit_votes
WHERE user_id = $1 AND venue_id = $2 LIMIT 1;

-- name: RecalculateVenueCredit :one
UPDATE venues
SET
    credit_score = COALESCE((SELECT SUM(score)::int FROM venue_credit_votes WHERE venue_id = @id::uuid), 0),
    credit_count = COALESCE((SELECT COUNT(*)::int FROM venue_credit_votes WHERE venue_id = @id::uuid), 0),
    high_credit_since = CASE
        WHEN status = 'PENDING'
            AND COALESCE((SELECT COUNT(*)::int FROM venue_credit_votes WHERE venue_id = @id::uuid), 0) >= @min_votes::int
            AND COALESCE((SELECT SUM(score)::int FROM venue_credit_votes WHERE venue_id = @id::uuid), 0) >= @promote_threshold::int
        THEN COALESCE(high_credit_since, NOW())
        ELSE NULL
    END,
    low_credit_since = CASE
        WHEN status = 'PENDING'
            AND COALESCE((SELECT COUNT(*)::int FROM venue_credit_votes WHERE venue_id = @id::uuid), 0) >= @min_votes::int
            AND COALESCE((SELECT SUM(score)::int FROM venue_credit_votes WHERE venue_id = @id::uuid), 0) <= @delete_threshold::int
        THEN COALESCE(low_credit_since, NOW())
        ELSE NULL
    END,
    updated_at = NOW()
WHERE id = @id::uuid
RETURNING id, status, credit_score, credit_count, high_credit_since, low_credit_since;

-- Credit Reset (작성자가 PENDING 콘텐츠를 수정해 기존 찬성이 무효가 될 때)
-- 호출 전에 Get*ForUpdate 로 엔티티 행을 잠가야 동시 투표와 어긋나지 않습니다.
-- name: ResetEventCreditVotes :many
WITH deleted AS (
    DELETE FROM event_credit_votes WHERE event_id = @id::uuid
    RETURNING user_id
), reset AS (
    UPDATE events
    SET credit_score = 0, credit_count = 0, high_credit_since = NULL, low_credit_since = NULL
    WHERE id = @id::uuid
)
SELECT user_id FROM deleted;

-- name: ResetArtistCreditVotes :many
WITH deleted AS (
    DELETE FROM artist_credit_votes WHERE artist_id = @id::uuid
    RETURNING user_id
), reset AS (
    UPDATE artists
    SET credit_score = 0, credit_count = 0, high_credit_since = NULL, low_credit_since = NULL
    WHERE id = @id::uuid
)
SELECT user_id FROM deleted;

-- name: ResetVenueCreditVotes :many
WITH deleted AS (
    DELETE FROM venue_credit_votes WHERE venue_id = @id::uuid
    RETURNING user_id
), reset AS (
    UPDATE venues
    SET credit_score = 0, credit_count = 0, high_credit_since = NULL, low_credit_since = NULL
    WHERE id = @id::uuid
)
SELECT user_id FROM deleted;

-- Sustained Lifecycle Transitions (Promote / Delete after sustained duration)
-- name: PromoteSustainedEvents :exec
UPDATE events
SET status = 'APPROVED', high_credit_since = NULL, low_credit_since = NULL, updated_at = NOW()
WHERE status = 'PENDING'
  AND high_credit_since IS NOT NULL
  AND high_credit_since <= $1;

-- name: DeleteSustainedLowCreditEvents :many
-- 삭제 전 스냅샷 기준으로 venue_id / 참가 아티스트를 함께 반환해 평점 재계산에 사용합니다.
-- (같은 문장의 CTE 밖 SELECT 는 CASCADE 로 지워지기 전의 event_artists 를 봅니다.)
WITH deleted AS (
    DELETE FROM events
    WHERE status = 'PENDING'
      AND low_credit_since IS NOT NULL
      AND low_credit_since <= $1
    RETURNING id, venue_id, author_id
)
SELECT d.id, d.venue_id, d.author_id, ea.artist_id
FROM deleted d
LEFT JOIN event_artists ea ON ea.event_id = d.id;

-- name: PromoteSustainedArtists :exec
UPDATE artists
SET status = 'APPROVED', high_credit_since = NULL, low_credit_since = NULL, updated_at = NOW()
WHERE status = 'PENDING'
  AND high_credit_since IS NOT NULL
  AND high_credit_since <= $1;

-- name: DeleteSustainedLowCreditArtists :many
DELETE FROM artists
WHERE status = 'PENDING'
  AND low_credit_since IS NOT NULL
  AND low_credit_since <= $1
RETURNING id, author_id;

-- name: PromoteSustainedVenues :exec
UPDATE venues
SET status = 'APPROVED', high_credit_since = NULL, low_credit_since = NULL, updated_at = NOW()
WHERE status = 'PENDING'
  AND high_credit_since IS NOT NULL
  AND high_credit_since <= $1;

-- name: DeleteSustainedLowCreditVenues :many
DELETE FROM venues
WHERE status = 'PENDING'
  AND low_credit_since IS NOT NULL
  AND low_credit_since <= $1
RETURNING id, author_id;
