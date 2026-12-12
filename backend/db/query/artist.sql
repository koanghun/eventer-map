-- name: CreateArtist :one
INSERT INTO artists (official_name, hiragana, disambiguation, gender, profile_image_url, status, author_id)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetArtist :one
SELECT * FROM artists
WHERE id = $1 LIMIT 1;

-- name: GetArtistForUpdate :one
SELECT * FROM artists
WHERE id = $1 FOR UPDATE LIMIT 1;

-- name: ListArtists :many
SELECT * FROM artists a
WHERE 
    a.status != 'REJECTED'
    AND (@status::varchar = '' OR a.status = @status)
    AND (
        @name_keyword::varchar = ''
        OR LOWER(a.official_name) LIKE LOWER(@name_keyword) || '%'
        OR a.hiragana LIKE @name_keyword || '%'
        -- Romaji query ("yonezu") converted in Go (convertRomajiReading); '' when not romaji.
        -- The LIKE prefixes use idx_artists_hiragana_pattern; the regex only rechecks them.
        OR (
            @reading_pattern::varchar != ''
            AND (a.hiragana LIKE @reading_prefix_a::varchar || '%' OR a.hiragana LIKE @reading_prefix_b::varchar || '%')
            AND a.hiragana ~ @reading_pattern
        )
    )
    AND (@cursor_id::uuid = '00000000-0000-0000-0000-000000000000'::uuid OR a.id > @cursor_id)
ORDER BY
    CASE WHEN a.status = 'APPROVED' THEN 0 ELSE 1 END,
    a.official_name ASC
LIMIT $1;

-- name: UpdateArtist :one
UPDATE artists
SET official_name = COALESCE(sqlc.narg('official_name'), official_name),
    hiragana = COALESCE(sqlc.narg('hiragana'), hiragana),
    disambiguation = COALESCE(sqlc.narg('disambiguation'), disambiguation),
    gender = COALESCE(sqlc.narg('gender'), gender),
    profile_image_url = COALESCE(sqlc.narg('profile_image_url'), profile_image_url),
    status = COALESCE(sqlc.narg('status'), status),
    updated_at = NOW()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: CheckArtistInEvent :one
SELECT EXISTS(
    SELECT 1 FROM event_artists WHERE artist_id = $1
);

-- name: ApproveArtist :one
UPDATE artists
SET status = 'APPROVED', high_credit_since = NULL, low_credit_since = NULL, updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: DeleteArtist :one
DELETE FROM artists
WHERE id = $1
RETURNING status, author_id;

-- name: ClearArtistProfileImage :exec
UPDATE artists
SET profile_image_url = NULL,
    updated_at = NOW()
WHERE id = $1;
