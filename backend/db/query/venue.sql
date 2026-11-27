-- name: CreateVenue :one
INSERT INTO venues (official_name, google_map_id, address, latitude, longitude, related_links, capacity, status, author_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: GetVenue :one
SELECT * FROM venues
WHERE id = $1 LIMIT 1;

-- name: SearchVenues :many
SELECT
    v.id,
    v.official_name,
    v.address,
    v.latitude,
    v.longitude,
    v.rating_sum,
    v.rating_count,
    v.status
FROM venues v
WHERE
    v.status != 'REJECTED'
    AND LOWER(v.official_name) LIKE LOWER(sqlc.arg('query')::varchar) || '%'
ORDER BY
    CASE WHEN v.status = 'APPROVED' THEN 0 ELSE 1 END,
    v.official_name ASC
LIMIT sqlc.arg('limit');

-- name: UpdateVenue :one
UPDATE venues
SET official_name = COALESCE(sqlc.narg('official_name'), official_name),
    google_map_id = COALESCE(sqlc.narg('google_map_id'), google_map_id),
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

-- name: DeleteVenue :exec
DELETE FROM venues
WHERE id = $1;
