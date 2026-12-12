-- name: CreateVenue :one
INSERT INTO venues (official_name, english_name, address, latitude, longitude, related_links, capacity, status, author_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: GetVenue :one
SELECT * FROM venues
WHERE id = $1 LIMIT 1;

-- name: GetVenueForUpdate :one
SELECT * FROM venues
WHERE id = $1 FOR UPDATE LIMIT 1;

-- name: SearchVenues :many
-- Matches official_name or english_name. The term is normalized in SQL with the same expression as the
-- venues.normalized_name / normalized_english_name generated columns,
-- so matching never depends on Go vs. DB locale rules. LIKE metacharacters in the term are escaped.
WITH search_term AS (
    SELECT
        t.term,
        replace(replace(replace(t.term, '\', '\\'), '%', '\%'), '_', '\_') AS escaped
    FROM (
        SELECT regexp_replace(LOWER(normalize(sqlc.arg('query')::text, NFKC)), '[[:space:]]+', '', 'g') AS term
    ) t
)
SELECT
    v.id,
    v.official_name,
    v.english_name,
    v.address,
    v.latitude,
    v.longitude,
    v.rating_sum,
    v.rating_count,
    v.status
FROM venues v
CROSS JOIN search_term st
WHERE
    v.status != 'REJECTED'
    AND st.term != ''
    AND (
        v.normalized_name LIKE '%' || st.escaped || '%'
        OR v.normalized_english_name LIKE '%' || st.escaped || '%'
    )
ORDER BY
    CASE
        WHEN v.normalized_name = st.term OR v.normalized_english_name = st.term THEN 0
        WHEN starts_with(v.normalized_name, st.term) OR starts_with(v.normalized_english_name, st.term) THEN 1
        ELSE 2
    END,
    CASE WHEN v.status = 'APPROVED' THEN 0 ELSE 1 END,
    v.official_name ASC
LIMIT sqlc.arg('limit');

-- name: FindDuplicateVenue :one
SELECT v.*
FROM venues v
WHERE
    v.status != 'REJECTED'
    AND (sqlc.narg('exclude_id')::uuid IS NULL OR v.id != sqlc.narg('exclude_id')::uuid)
    -- NULLIF turns an empty name into NULL so it never matches.
    AND v.normalized_name = NULLIF(regexp_replace(LOWER(normalize(sqlc.arg('official_name')::text, NFKC)), '[[:space:]]+', '', 'g'), '')
ORDER BY
    CASE WHEN v.status = 'APPROVED' THEN 0 ELSE 1 END,
    v.created_at ASC
LIMIT 1;

-- name: LockVenueRegistration :exec
SELECT pg_advisory_xact_lock(hashtext(sqlc.arg('lock_key')::text));

-- name: UpdateVenue :one
UPDATE venues
SET official_name = COALESCE(sqlc.narg('official_name'), official_name),
    -- NULL keeps the current value; an empty string clears it to NULL.
    english_name = CASE
        WHEN sqlc.narg('english_name')::varchar IS NULL THEN english_name
        ELSE NULLIF(sqlc.narg('english_name')::varchar, '')
    END,
    address = COALESCE(sqlc.narg('address'), address),
    latitude = COALESCE(sqlc.narg('latitude'), latitude),
    longitude = COALESCE(sqlc.narg('longitude'), longitude),
    related_links = COALESCE(sqlc.narg('related_links'), related_links),
    capacity = COALESCE(sqlc.narg('capacity'), capacity),
    status = COALESCE(sqlc.narg('status'), status),
    updated_at = NOW()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: CheckVenueInEvent :one
SELECT EXISTS(
    SELECT 1 FROM events WHERE venue_id = $1
);

-- name: ApproveVenue :one
UPDATE venues
SET status = 'APPROVED', high_credit_since = NULL, low_credit_since = NULL, updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: DeleteVenue :one
DELETE FROM venues
WHERE id = $1
RETURNING status, author_id;

-- name: ListNearbyVenues :many
-- Haversine distance; the latitude band prefilter keeps the scan cheap without an extension.
SELECT
    n.id,
    n.official_name,
    n.address,
    n.latitude,
    n.longitude,
    n.rating_sum,
    n.rating_count,
    n.status,
    n.distance_meters::float8 AS distance_meters
FROM (
    SELECT
        v.*,
        2 * 6371008.8 * asin(sqrt(LEAST(1.0,
            power(sin(radians(v.latitude - sqlc.arg('latitude')::float8) / 2), 2)
            + cos(radians(sqlc.arg('latitude')::float8)) * cos(radians(v.latitude))
              * power(sin(radians(v.longitude - sqlc.arg('longitude')::float8) / 2), 2)
        ))) AS distance_meters
    FROM venues v
    WHERE
        v.status != 'REJECTED'
        AND v.latitude BETWEEN sqlc.arg('latitude')::float8 - sqlc.arg('radius_meters')::float8 / 111000.0
                           AND sqlc.arg('latitude')::float8 + sqlc.arg('radius_meters')::float8 / 111000.0
) n
WHERE n.distance_meters <= sqlc.arg('radius_meters')::float8
ORDER BY n.distance_meters ASC, n.id ASC
LIMIT sqlc.arg('limit');
