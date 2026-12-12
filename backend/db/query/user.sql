-- name: CreateUser :one
INSERT INTO users (email, display_name, password_hash, google_id, x_id, x_username, is_email_verified)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetUserByEmail :one
SELECT * FROM users
WHERE email = $1 LIMIT 1;

-- name: GetUserByGoogleID :one
SELECT * FROM users
WHERE google_id = $1 LIMIT 1;

-- name: GetUserByXID :one
SELECT * FROM users
WHERE x_id = $1 LIMIT 1;

-- name: GetUserByID :one
SELECT * FROM users
WHERE id = $1 LIMIT 1;

-- name: CheckNicknameExists :one
SELECT EXISTS(SELECT 1 FROM users WHERE display_name = $1);

-- name: UpdateUserEmailVerifiedByEmail :exec
UPDATE users
SET is_email_verified = $2, updated_at = NOW()
WHERE email = $1;

-- name: UpdateUserProfile :one
UPDATE users
SET display_name = $2, updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateUserPassword :exec
UPDATE users
SET password_hash = $2, token_version = token_version + 1, updated_at = NOW()
WHERE id = $1;

-- name: IncrementUserTokenVersion :exec
UPDATE users
SET token_version = token_version + 1, updated_at = NOW()
WHERE id = $1;

-- name: UpdateUserGoogleID :exec
UPDATE users
SET google_id = $2, updated_at = NOW()
WHERE id = $1;

-- name: UpdateUserXAccount :exec
UPDATE users
SET x_id = $2, x_username = $3, updated_at = NOW()
WHERE id = $1;

-- name: UpdateUnverifiedUserSignup :execrows
UPDATE users
SET display_name = $2, password_hash = $3
WHERE id = $1 AND is_email_verified = false;

-- name: DeleteUser :exec
DELETE FROM users
WHERE id = $1;

-- name: ClaimPendingUser :one
-- A verified Google/X identity takes over an unverified email signup with the same email:
-- the squatter's password and nickname are replaced and outstanding refresh tokens are revoked.
UPDATE users
SET display_name = sqlc.arg('display_name'),
    google_id = COALESCE(sqlc.narg('google_id'), google_id),
    x_id = COALESCE(sqlc.narg('x_id'), x_id),
    x_username = COALESCE(sqlc.narg('x_username'), x_username),
    password_hash = NULL,
    is_email_verified = true,
    token_version = token_version + 1,
    updated_at = NOW()
WHERE id = sqlc.arg('id')
  AND is_email_verified = false
  AND google_id IS NULL
  AND x_id IS NULL
RETURNING *;

-- name: RecordFailedLogin :one
-- The max_attempts-th consecutive failure locks password login until lock_until and restarts the count.
UPDATE users
SET failed_login_attempts = CASE WHEN failed_login_attempts + 1 >= sqlc.arg('max_attempts')::int
                                 THEN 0 ELSE failed_login_attempts + 1 END,
    login_locked_until = CASE WHEN failed_login_attempts + 1 >= sqlc.arg('max_attempts')::int
                              THEN sqlc.arg('lock_until')::timestamptz ELSE login_locked_until END
WHERE id = sqlc.arg('id')
RETURNING login_locked_until;

-- name: ResetFailedLogins :execrows
-- Affects no row while locked, so a correct guess racing a concurrent lockout is refused.
UPDATE users
SET failed_login_attempts = 0, login_locked_until = NULL
WHERE id = $1 AND (login_locked_until IS NULL OR login_locked_until <= NOW());

-- name: CreateRefreshToken :exec
-- Also purges the user's expired tokens, so the table needs no background cleanup.
WITH purged AS (
    DELETE FROM refresh_tokens
    WHERE user_id = sqlc.arg('user_id') AND expires_at < NOW()
)
INSERT INTO refresh_tokens (id, user_id, expires_at)
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('expires_at'));

-- name: UseRefreshToken :one
-- Marks the token used and reports whether its first use falls within the grace window
-- (true on first use and for concurrent refreshes from several tabs; false on reuse).
UPDATE refresh_tokens
SET used_at = COALESCE(used_at, NOW())
WHERE id = sqlc.arg('id') AND user_id = sqlc.arg('user_id')
RETURNING (used_at >= NOW() - sqlc.arg('grace_seconds')::int * INTERVAL '1 second')::boolean AS within_grace;

-- name: SetUserProfileImage :one
UPDATE users
SET profile_image_url = sqlc.narg('profile_image_url'), updated_at = NOW()
WHERE id = @id
RETURNING *;
