-- name: CreateEvent :one
INSERT INTO events (title, venue_id, opening_time, start_time, end_time, related_links, status, author_id, event_type, category)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: GetEvent :one
SELECT * FROM events
WHERE id = $1 LIMIT 1;

-- name: CountEventAttendees :one
SELECT COUNT(*)::int FROM event_user_actions
WHERE event_id = $1 AND status = 2;

-- name: GetEventForUpdate :one
SELECT * FROM events
WHERE id = $1 FOR UPDATE LIMIT 1;

-- name: RecalculateVenueRatingFromEvents :exec
UPDATE venues v
SET
    rating_sum = COALESCE((
        SELECT SUM(e.rating_sum / e.rating_count)
        FROM events e
        WHERE e.venue_id = v.id AND e.rating_count > 0
    ), 0),
    rating_count = COALESCE((
        SELECT COUNT(*)::int
        FROM events e
        WHERE e.venue_id = v.id AND e.rating_count > 0
    ), 0),
    updated_at = NOW()
WHERE v.id = $1;

-- name: RecalculateEventArtistsRatingFromEvents :exec
UPDATE artists a
SET
    rating_sum = COALESCE((
        SELECT SUM(e.rating_sum / e.rating_count)
        FROM event_artists ea2
        JOIN events e ON ea2.event_id = e.id
        WHERE ea2.artist_id = a.id AND e.rating_count > 0
    ), 0),
    rating_count = COALESCE((
        SELECT COUNT(*)::int
        FROM event_artists ea2
        JOIN events e ON ea2.event_id = e.id
        WHERE ea2.artist_id = a.id AND e.rating_count > 0
    ), 0),
    updated_at = NOW()
WHERE a.id IN (
    SELECT ea.artist_id FROM event_artists ea WHERE ea.event_id = $1
);

-- name: RecalculateArtistRatingFromEvents :exec
UPDATE artists a
SET
    rating_sum = COALESCE((
        SELECT SUM(e.rating_sum / e.rating_count)
        FROM event_artists ea
        JOIN events e ON ea.event_id = e.id
        WHERE ea.artist_id = a.id AND e.rating_count > 0
    ), 0),
    rating_count = COALESCE((
        SELECT COUNT(*)::int
        FROM event_artists ea
        JOIN events e ON ea.event_id = e.id
        WHERE ea.artist_id = a.id AND e.rating_count > 0
    ), 0),
    updated_at = NOW()
WHERE a.id = $1;

-- name: ListEvents :many
WITH ranked_events AS (
    SELECT
        e.id,
        e.title,
        e.venue_id,
        COALESCE(v.official_name, '')::varchar AS venue_name,
        COALESCE(v.latitude, 0)::double precision AS latitude,
        COALESCE(v.longitude, 0)::double precision AS longitude,
        e.start_time,
        e.end_time,
        e.event_type,
        e.category,
        e.rating_sum,
        e.rating_count,
        (SELECT COUNT(*)::int FROM event_user_actions eua WHERE eua.event_id = e.id AND eua.status = 2)::int AS attendee_count,
        e.status,
        (CASE WHEN e.ultra_orange_expires_at > NOW() THEN e.ultra_orange_count ELSE 0 END)::int AS active_ultra_orange_count,
        e.ultra_orange_expires_at
    FROM events e
    LEFT JOIN venues v ON e.venue_id = v.id
    WHERE
        (sqlc.narg('min_lat')::double precision IS NULL OR v.latitude >= sqlc.narg('min_lat'))
        AND (sqlc.narg('max_lat')::double precision IS NULL OR v.latitude <= sqlc.narg('max_lat'))
        AND (sqlc.narg('min_lng')::double precision IS NULL OR v.longitude >= sqlc.narg('min_lng'))
        AND (sqlc.narg('max_lng')::double precision IS NULL OR v.longitude <= sqlc.narg('max_lng'))
        AND (
            (
                (sqlc.narg('start_time_from')::timestamptz IS NULL OR e.end_time >= sqlc.narg('start_time_from'))
                AND (sqlc.narg('start_time_to')::timestamptz IS NULL OR e.start_time <= sqlc.narg('start_time_to'))
            )
            -- 울트라 오렌지 효과 중인 이벤트는 검색 기간과 무관하게 표시 (종료 전까지)
            OR (e.ultra_orange_expires_at > NOW() AND e.end_time >= NOW())
        )
        AND (sqlc.narg('venue_id')::uuid IS NULL OR e.venue_id = sqlc.narg('venue_id'))
        AND (sqlc.narg('artist_id')::uuid IS NULL OR EXISTS (
            SELECT 1 FROM event_artists ea
            WHERE ea.event_id = e.id AND ea.artist_id = sqlc.narg('artist_id')
        ))
        AND (sqlc.narg('status')::varchar IS NULL OR e.status = sqlc.narg('status'))
        AND (
            sqlc.narg('categories')::varchar[] IS NULL
            OR cardinality(sqlc.narg('categories')::varchar[]) = 0
            OR e.category = ANY(sqlc.narg('categories')::varchar[])
        )
    ORDER BY active_ultra_orange_count DESC, attendee_count DESC, e.start_time ASC, e.id ASC
    LIMIT sqlc.arg('limit')
)
SELECT
    re.id,
    re.title,
    re.venue_id,
    re.venue_name,
    re.latitude,
    re.longitude,
    re.start_time,
    re.end_time,
    re.event_type,
    re.category,
    re.rating_sum,
    re.rating_count,
    re.attendee_count,
    re.status,
    re.active_ultra_orange_count AS ultra_orange_count,
    re.ultra_orange_expires_at,
    COALESCE(ta.official_name, '')::varchar AS top_artist_name,
    COALESCE(ta.profile_image_url, '')::varchar AS top_artist_profile_image_url
FROM ranked_events re
LEFT JOIN LATERAL (
    SELECT
        a.official_name,
        a.profile_image_url,
        CASE WHEN a.rating_count > 0 THEN a.rating_sum / a.rating_count ELSE 0 END AS artist_avg_rating
    FROM event_artists ea
    JOIN artists a ON ea.artist_id = a.id
    WHERE ea.event_id = re.id
    ORDER BY
        artist_avg_rating DESC,
        a.rating_count DESC,
        a.official_name ASC
    LIMIT 1
) ta ON true
ORDER BY re.active_ultra_orange_count DESC, re.attendee_count DESC, re.start_time ASC, re.id ASC;

-- name: ListEventsByArtist :many
-- MATERIALIZED: 인라인되면 플래너가 idx_events_start_time 순서로 과거 이벤트 전체를 훑는 계획을 고를 수 있다
WITH artist_events AS MATERIALIZED (
    SELECT e.id, e.title, e.venue_id, e.start_time, e.end_time, e.event_type, e.category, e.rating_sum, e.rating_count, e.status, e.ultra_orange_count, e.ultra_orange_expires_at
    FROM event_artists fa
    JOIN events e ON e.id = fa.event_id
    WHERE
        fa.artist_id = sqlc.arg('artist_id')
        AND (
            (
                (sqlc.narg('start_time_from')::timestamptz IS NULL OR e.end_time >= sqlc.narg('start_time_from'))
                AND (sqlc.narg('start_time_to')::timestamptz IS NULL OR e.start_time <= sqlc.narg('start_time_to'))
            )
            -- 울트라 오렌지 효과 중인 이벤트는 검색 기간과 무관하게 표시 (종료 전까지)
            OR (e.ultra_orange_expires_at > NOW() AND e.end_time >= NOW())
        )
        AND (sqlc.narg('venue_id')::uuid IS NULL OR e.venue_id = sqlc.narg('venue_id'))
        AND (sqlc.narg('status')::varchar IS NULL OR e.status = sqlc.narg('status'))
        AND (
            sqlc.narg('categories')::varchar[] IS NULL
            OR cardinality(sqlc.narg('categories')::varchar[]) = 0
            OR e.category = ANY(sqlc.narg('categories')::varchar[])
        )
),
ranked_events AS (
    SELECT
        ae.id,
        ae.title,
        ae.venue_id,
        COALESCE(v.official_name, '')::varchar AS venue_name,
        COALESCE(v.latitude, 0)::double precision AS latitude,
        COALESCE(v.longitude, 0)::double precision AS longitude,
        ae.start_time,
        ae.end_time,
        ae.event_type,
        ae.category,
        ae.rating_sum,
        ae.rating_count,
        (SELECT COUNT(*)::int FROM event_user_actions eua WHERE eua.event_id = ae.id AND eua.status = 2)::int AS attendee_count,
        ae.status,
        (CASE WHEN ae.ultra_orange_expires_at > NOW() THEN ae.ultra_orange_count ELSE 0 END)::int AS active_ultra_orange_count,
        ae.ultra_orange_expires_at
    FROM artist_events ae
    LEFT JOIN venues v ON ae.venue_id = v.id
    WHERE
        (sqlc.narg('min_lat')::double precision IS NULL OR v.latitude >= sqlc.narg('min_lat'))
        AND (sqlc.narg('max_lat')::double precision IS NULL OR v.latitude <= sqlc.narg('max_lat'))
        AND (sqlc.narg('min_lng')::double precision IS NULL OR v.longitude >= sqlc.narg('min_lng'))
        AND (sqlc.narg('max_lng')::double precision IS NULL OR v.longitude <= sqlc.narg('max_lng'))
    ORDER BY active_ultra_orange_count DESC, ae.start_time ASC, ae.id ASC
    LIMIT sqlc.arg('limit')
)
SELECT
    re.id,
    re.title,
    re.venue_id,
    re.venue_name,
    re.latitude,
    re.longitude,
    re.start_time,
    re.end_time,
    re.event_type,
    re.category,
    re.rating_sum,
    re.rating_count,
    re.attendee_count,
    re.status,
    re.active_ultra_orange_count AS ultra_orange_count,
    re.ultra_orange_expires_at,
    COALESCE(ta.official_name, '')::varchar AS top_artist_name,
    COALESCE(ta.profile_image_url, '')::varchar AS top_artist_profile_image_url
FROM ranked_events re
LEFT JOIN LATERAL (
    SELECT
        a.official_name,
        a.profile_image_url,
        CASE WHEN a.rating_count > 0 THEN a.rating_sum / a.rating_count ELSE 0 END AS artist_avg_rating
    FROM event_artists ea
    JOIN artists a ON ea.artist_id = a.id
    WHERE ea.event_id = re.id
    ORDER BY
        artist_avg_rating DESC,
        a.rating_count DESC,
        a.official_name ASC
    LIMIT 1
) ta ON true
ORDER BY re.active_ultra_orange_count DESC, re.start_time ASC, re.id ASC;

-- name: ListEventsByVenue :many
WITH ranked_events AS (
    SELECT
        e.id,
        e.title,
        e.venue_id,
        COALESCE(v.official_name, '')::varchar AS venue_name,
        COALESCE(v.latitude, 0)::double precision AS latitude,
        COALESCE(v.longitude, 0)::double precision AS longitude,
        e.start_time,
        e.end_time,
        e.event_type,
        e.category,
        e.rating_sum,
        e.rating_count,
        (SELECT COUNT(*)::int FROM event_user_actions eua WHERE eua.event_id = e.id AND eua.status = 2)::int AS attendee_count,
        e.status,
        (CASE WHEN e.ultra_orange_expires_at > NOW() THEN e.ultra_orange_count ELSE 0 END)::int AS active_ultra_orange_count,
        e.ultra_orange_expires_at
    FROM events e
    LEFT JOIN venues v ON e.venue_id = v.id
    WHERE
        e.venue_id = sqlc.arg('venue_id')
        AND (sqlc.narg('min_lat')::double precision IS NULL OR v.latitude >= sqlc.narg('min_lat'))
        AND (sqlc.narg('max_lat')::double precision IS NULL OR v.latitude <= sqlc.narg('max_lat'))
        AND (sqlc.narg('min_lng')::double precision IS NULL OR v.longitude >= sqlc.narg('min_lng'))
        AND (sqlc.narg('max_lng')::double precision IS NULL OR v.longitude <= sqlc.narg('max_lng'))
        AND (
            (
                (sqlc.narg('start_time_from')::timestamptz IS NULL OR e.end_time >= sqlc.narg('start_time_from'))
                AND (sqlc.narg('start_time_to')::timestamptz IS NULL OR e.start_time <= sqlc.narg('start_time_to'))
            )
            -- 울트라 오렌지 효과 중인 이벤트는 검색 기간과 무관하게 표시 (종료 전까지)
            OR (e.ultra_orange_expires_at > NOW() AND e.end_time >= NOW())
        )
        AND (sqlc.narg('status')::varchar IS NULL OR e.status = sqlc.narg('status'))
        AND (
            sqlc.narg('categories')::varchar[] IS NULL
            OR cardinality(sqlc.narg('categories')::varchar[]) = 0
            OR e.category = ANY(sqlc.narg('categories')::varchar[])
        )
    ORDER BY active_ultra_orange_count DESC, e.start_time ASC, e.id ASC
    LIMIT sqlc.arg('limit')
)
SELECT
    re.id,
    re.title,
    re.venue_id,
    re.venue_name,
    re.latitude,
    re.longitude,
    re.start_time,
    re.end_time,
    re.event_type,
    re.category,
    re.rating_sum,
    re.rating_count,
    re.attendee_count,
    re.status,
    re.active_ultra_orange_count AS ultra_orange_count,
    re.ultra_orange_expires_at,
    COALESCE(ta.official_name, '')::varchar AS top_artist_name,
    COALESCE(ta.profile_image_url, '')::varchar AS top_artist_profile_image_url
FROM ranked_events re
LEFT JOIN LATERAL (
    SELECT
        a.official_name,
        a.profile_image_url,
        CASE WHEN a.rating_count > 0 THEN a.rating_sum / a.rating_count ELSE 0 END AS artist_avg_rating
    FROM event_artists ea
    JOIN artists a ON ea.artist_id = a.id
    WHERE ea.event_id = re.id
    ORDER BY
        artist_avg_rating DESC,
        a.rating_count DESC,
        a.official_name ASC
    LIMIT 1
) ta ON true
ORDER BY re.active_ultra_orange_count DESC, re.start_time ASC, re.id ASC;

-- name: ListMyActionEvents :many
WITH ranked_events AS (
    SELECT
        e.id,
        e.title,
        e.venue_id,
        COALESCE(v.official_name, '')::varchar AS venue_name,
        COALESCE(v.latitude, 0)::double precision AS latitude,
        COALESCE(v.longitude, 0)::double precision AS longitude,
        e.start_time,
        e.end_time,
        e.event_type,
        e.category,
        e.rating_sum,
        e.rating_count,
        (SELECT COUNT(*)::int FROM event_user_actions eua2 WHERE eua2.event_id = e.id AND eua2.status = 2)::int AS attendee_count,
        e.status,
        (CASE WHEN e.ultra_orange_expires_at > NOW() THEN e.ultra_orange_count ELSE 0 END)::int AS active_ultra_orange_count,
        e.ultra_orange_expires_at
    FROM event_user_actions eua
    JOIN events e ON e.id = eua.event_id
    LEFT JOIN venues v ON e.venue_id = v.id
    WHERE
        eua.user_id = sqlc.arg('user_id')
        AND eua.status = sqlc.arg('action_status')
        AND (sqlc.narg('min_lat')::double precision IS NULL OR v.latitude >= sqlc.narg('min_lat'))
        AND (sqlc.narg('max_lat')::double precision IS NULL OR v.latitude <= sqlc.narg('max_lat'))
        AND (sqlc.narg('min_lng')::double precision IS NULL OR v.longitude >= sqlc.narg('min_lng'))
        AND (sqlc.narg('max_lng')::double precision IS NULL OR v.longitude <= sqlc.narg('max_lng'))
        AND (sqlc.narg('start_time_from')::timestamptz IS NULL OR e.end_time >= sqlc.narg('start_time_from'))
        AND (sqlc.narg('start_time_to')::timestamptz IS NULL OR e.start_time <= sqlc.narg('start_time_to'))
        AND (sqlc.narg('venue_id')::uuid IS NULL OR e.venue_id = sqlc.narg('venue_id'))
        AND (sqlc.narg('artist_id')::uuid IS NULL OR EXISTS (
            SELECT 1 FROM event_artists ea
            WHERE ea.event_id = e.id AND ea.artist_id = sqlc.narg('artist_id')
        ))
        AND (sqlc.narg('status')::varchar IS NULL OR e.status = sqlc.narg('status'))
        AND (
            sqlc.narg('categories')::varchar[] IS NULL
            OR cardinality(sqlc.narg('categories')::varchar[]) = 0
            OR e.category = ANY(sqlc.narg('categories')::varchar[])
        )
    ORDER BY e.start_time DESC, e.id ASC
    LIMIT sqlc.arg('limit')
)
SELECT
    re.id,
    re.title,
    re.venue_id,
    re.venue_name,
    re.latitude,
    re.longitude,
    re.start_time,
    re.end_time,
    re.event_type,
    re.category,
    re.rating_sum,
    re.rating_count,
    re.attendee_count,
    re.status,
    re.active_ultra_orange_count AS ultra_orange_count,
    re.ultra_orange_expires_at,
    COALESCE(ta.official_name, '')::varchar AS top_artist_name,
    COALESCE(ta.profile_image_url, '')::varchar AS top_artist_profile_image_url
FROM ranked_events re
LEFT JOIN LATERAL (
    SELECT
        a.official_name,
        a.profile_image_url,
        CASE WHEN a.rating_count > 0 THEN a.rating_sum / a.rating_count ELSE 0 END AS artist_avg_rating
    FROM event_artists ea
    JOIN artists a ON ea.artist_id = a.id
    WHERE ea.event_id = re.id
    ORDER BY
        artist_avg_rating DESC,
        a.rating_count DESC,
        a.official_name ASC
    LIMIT 1
) ta ON true
ORDER BY re.start_time DESC, re.id ASC;

-- name: ListFollowingArtistsEventsForMap :many
WITH followed_event_ids AS (
    SELECT DISTINCT ea.event_id
    FROM user_artist_follows uaf
    JOIN event_artists ea ON ea.artist_id = uaf.artist_id
    JOIN events e_check ON e_check.id = ea.event_id
    WHERE uaf.user_id = sqlc.arg('user_id')
      AND e_check.status <> 'REJECTED'
      AND (
          sqlc.narg('created_after')::timestamptz IS NULL
          OR (
              e_check.created_at > GREATEST(sqlc.narg('created_after')::timestamptz, uaf.created_at)
              AND e_check.end_time >= NOW()
              AND e_check.author_id IS DISTINCT FROM sqlc.arg('user_id')
          )
      )
),
ranked_events AS (
    SELECT
        e.id,
        e.title,
        e.venue_id,
        COALESCE(v.official_name, '')::varchar AS venue_name,
        COALESCE(v.latitude, 0)::double precision AS latitude,
        COALESCE(v.longitude, 0)::double precision AS longitude,
        e.start_time,
        e.end_time,
        e.event_type,
        e.category,
        e.rating_sum,
        e.rating_count,
        (SELECT COUNT(*)::int FROM event_user_actions eua WHERE eua.event_id = e.id AND eua.status = 2)::int AS attendee_count,
        e.status,
        (CASE WHEN e.ultra_orange_expires_at > NOW() THEN e.ultra_orange_count ELSE 0 END)::int AS active_ultra_orange_count,
        e.ultra_orange_expires_at
    FROM followed_event_ids fe
    JOIN events e ON e.id = fe.event_id
    LEFT JOIN venues v ON e.venue_id = v.id
    WHERE
        (sqlc.narg('min_lat')::double precision IS NULL OR v.latitude >= sqlc.narg('min_lat'))
        AND (sqlc.narg('max_lat')::double precision IS NULL OR v.latitude <= sqlc.narg('max_lat'))
        AND (sqlc.narg('min_lng')::double precision IS NULL OR v.longitude >= sqlc.narg('min_lng'))
        AND (sqlc.narg('max_lng')::double precision IS NULL OR v.longitude <= sqlc.narg('max_lng'))
        AND (sqlc.narg('start_time_from')::timestamptz IS NULL OR e.end_time >= sqlc.narg('start_time_from'))
        AND (sqlc.narg('start_time_to')::timestamptz IS NULL OR e.start_time <= sqlc.narg('start_time_to'))
        AND (sqlc.narg('venue_id')::uuid IS NULL OR e.venue_id = sqlc.narg('venue_id'))
        AND (sqlc.narg('status')::varchar IS NULL OR e.status = sqlc.narg('status'))
        AND (
            sqlc.narg('categories')::varchar[] IS NULL
            OR cardinality(sqlc.narg('categories')::varchar[]) = 0
            OR e.category = ANY(sqlc.narg('categories')::varchar[])
        )
    ORDER BY e.start_time ASC, e.id ASC
    LIMIT sqlc.arg('limit')
)
SELECT
    re.id,
    re.title,
    re.venue_id,
    re.venue_name,
    re.latitude,
    re.longitude,
    re.start_time,
    re.end_time,
    re.event_type,
    re.category,
    re.rating_sum,
    re.rating_count,
    re.attendee_count,
    re.status,
    re.active_ultra_orange_count AS ultra_orange_count,
    re.ultra_orange_expires_at,
    COALESCE(ta.official_name, '')::varchar AS top_artist_name,
    COALESCE(ta.profile_image_url, '')::varchar AS top_artist_profile_image_url
FROM ranked_events re
LEFT JOIN LATERAL (
    SELECT
        a.official_name,
        a.profile_image_url,
        CASE WHEN a.rating_count > 0 THEN a.rating_sum / a.rating_count ELSE 0 END AS artist_avg_rating
    FROM event_artists ea
    JOIN artists a ON ea.artist_id = a.id
    WHERE ea.event_id = re.id
    ORDER BY
        artist_avg_rating DESC,
        a.rating_count DESC,
        a.official_name ASC
    LIMIT 1
) ta ON true
ORDER BY re.start_time ASC, re.id ASC;

-- name: UpdateEvent :one
UPDATE events
SET title = COALESCE(sqlc.narg('title'), title),
    venue_id = COALESCE(sqlc.narg('venue_id'), venue_id),
    opening_time = CASE WHEN sqlc.arg('clear_opening_time')::boolean THEN NULL ELSE COALESCE(sqlc.narg('opening_time'), opening_time) END,
    start_time = COALESCE(sqlc.narg('start_time'), start_time),
    end_time = COALESCE(sqlc.narg('end_time'), end_time),
    related_links = COALESCE(sqlc.narg('related_links'), related_links),
    category = COALESCE(sqlc.narg('category'), category),
    status = COALESCE(sqlc.narg('status'), status),
    updated_at = NOW()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: UpdateEventRating :exec
UPDATE events
SET rating_sum = GREATEST(0::double precision, rating_sum + sqlc.arg('score_delta')),
    rating_count = GREATEST(0, rating_count + sqlc.arg('count_delta'))
WHERE id = sqlc.arg('id');

-- name: AddArtistToEvent :exec
INSERT INTO event_artists (event_id, artist_id)
VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: ClearArtistsFromEvent :exec
DELETE FROM event_artists
WHERE event_id = $1;

-- name: GetArtistsForEvent :many
SELECT a.*
FROM artists a
JOIN event_artists ea ON a.id = ea.artist_id
WHERE ea.event_id = $1
ORDER BY
    CASE
        WHEN a.rating_count > 0 THEN a.rating_sum / a.rating_count
        ELSE 0
    END DESC,
    a.official_name ASC;

-- name: UpsertUserEventAction :exec
INSERT INTO event_user_actions (user_id, event_id, status)
VALUES ($1, $2, $3)
ON CONFLICT (user_id, event_id)
DO UPDATE SET status = EXCLUDED.status;

-- name: DeleteUserEventAction :exec
DELETE FROM event_user_actions
WHERE user_id = $1 AND event_id = $2;

-- name: LockUserEventAction :exec
-- 같은 (유저, 이벤트)의 참가·평가 변경을 트랜잭션 끝까지 직렬화합니다.
-- 상태 판정과 덮어쓰기 사이에 다른 요청이 끼어들어 포인트가 이중 지급되는 것을 막습니다.
SELECT pg_advisory_xact_lock(hashtext('event_action:' || sqlc.arg('user_id')::uuid::text || ':' || sqlc.arg('event_id')::uuid::text));

-- name: AttendEvent :execrows
-- 참가(status=2)로 바꿉니다. 새로 참가 상태가 된 경우에만 1을 반환합니다(포인트 지급 기준).
INSERT INTO event_user_actions (user_id, event_id, status)
VALUES (@user_id, @event_id, 2)
ON CONFLICT (user_id, event_id)
DO UPDATE SET status = EXCLUDED.status
WHERE event_user_actions.status <> EXCLUDED.status;

-- name: LeaveEventAttendance :execrows
-- 참가(status=2) 중이면 관심(status=1)으로 내립니다. 참가 중이었던 경우에만 1을 반환합니다(포인트 회수 기준).
UPDATE event_user_actions
SET status = 1
WHERE user_id = @user_id AND event_id = @event_id AND status = 2;

-- name: GetUserEventAction :one
SELECT status FROM event_user_actions
WHERE user_id = $1 AND event_id = $2 LIMIT 1;

-- name: ListUserEventActions :many
SELECT eua.user_id, eua.event_id, eua.status, uer.score AS rating
FROM event_user_actions eua
LEFT JOIN user_event_ratings uer ON eua.user_id = uer.user_id AND eua.event_id = uer.event_id
WHERE eua.user_id = $1
ORDER BY eua.event_id;

-- name: RateEvent :one
-- 새로 평가한 경우 inserted = true (기존 평가 수정이면 false).
INSERT INTO user_event_ratings (user_id, event_id, score)
VALUES ($1, $2, $3)
ON CONFLICT (user_id, event_id) DO UPDATE SET score = EXCLUDED.score
RETURNING (xmax = 0)::boolean AS inserted;

-- name: DeleteUserEventRating :one
DELETE FROM user_event_ratings
WHERE user_id = $1 AND event_id = $2
RETURNING score;

-- name: GetUserRatingForEvent :one
SELECT * FROM user_event_ratings
WHERE user_id = $1 AND event_id = $2 LIMIT 1;

-- name: GetEventAttendees :many
SELECT u.id, u.email, u.display_name, u.created_at
FROM users u
JOIN event_user_actions eua ON u.id = eua.user_id
WHERE eua.event_id = $1 AND eua.status = 2
  AND NOT EXISTS (
      SELECT 1 FROM user_blocks ub
      WHERE (ub.blocker_id = $2 AND ub.blocked_id = u.id)
         OR (ub.blocker_id = u.id AND ub.blocked_id = $2)
  )
ORDER BY u.created_at DESC
LIMIT $3 OFFSET $4;

-- name: ApproveEvent :one
UPDATE events
SET status = 'APPROVED', high_credit_since = NULL, low_credit_since = NULL, updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: DeleteEvent :one
DELETE FROM events
WHERE id = $1
RETURNING status, author_id;

-- name: AddEventUltraOrange :one
-- 효과 중이면 개수를 누적하고 만료를 duration_minutes만큼 연장, 만료됐으면 새로 시작합니다.
UPDATE events
SET ultra_orange_count = CASE
        WHEN ultra_orange_expires_at > NOW() THEN ultra_orange_count + sqlc.arg('amount')::int
        ELSE sqlc.arg('amount')::int
    END,
    ultra_orange_expires_at = GREATEST(COALESCE(ultra_orange_expires_at, NOW()), NOW())
        + make_interval(mins => sqlc.arg('duration_minutes')::int)
WHERE id = sqlc.arg('id')
RETURNING ultra_orange_count, ultra_orange_expires_at;

-- name: ListUserAttendedEventsInRange :many
SELECT e.id, e.title, e.start_time,
       v.id AS venue_id, v.official_name AS venue_name, v.address AS venue_address,
       v.latitude AS venue_latitude, v.longitude AS venue_longitude
FROM event_user_actions eua
JOIN events e ON e.id = eua.event_id
LEFT JOIN venues v ON v.id = e.venue_id
WHERE eua.user_id = sqlc.arg('user_id')
  AND eua.status = 2
  AND e.status != 'REJECTED'
  AND e.start_time >= sqlc.arg('range_start')
  AND e.start_time < sqlc.arg('range_end')
ORDER BY e.start_time, e.id;

-- name: ListUserAttendedArtistCountsInRange :many
SELECT a.id, a.official_name, COUNT(*)::int AS event_count
FROM event_user_actions eua
JOIN events e ON e.id = eua.event_id
JOIN event_artists ea ON ea.event_id = e.id
JOIN artists a ON a.id = ea.artist_id
WHERE eua.user_id = sqlc.arg('user_id')
  AND eua.status = 2
  AND e.status != 'REJECTED'
  AND a.status != 'REJECTED'
  AND e.start_time >= sqlc.arg('range_start')
  AND e.start_time < sqlc.arg('range_end')
GROUP BY a.id, a.official_name
ORDER BY event_count DESC, a.official_name, a.id;
