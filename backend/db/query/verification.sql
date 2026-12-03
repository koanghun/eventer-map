-- name: CreateVerificationToken :one
INSERT INTO verification_tokens (email, code, expires_at, attempts, send_count, send_window_started_at)
VALUES ($1, $2, $3, 0, 1, NOW())
ON CONFLICT (email) DO UPDATE
SET code = EXCLUDED.code, expires_at = EXCLUDED.expires_at, attempts = 0,
    send_count = CASE WHEN verification_tokens.send_window_started_at <= NOW() - INTERVAL '1 hour'
                      THEN 1 ELSE verification_tokens.send_count + 1 END,
    send_window_started_at = CASE WHEN verification_tokens.send_window_started_at <= NOW() - INTERVAL '1 hour'
                                  THEN NOW() ELSE verification_tokens.send_window_started_at END
RETURNING *;

-- name: GetVerificationTokenByEmail :one
SELECT * FROM verification_tokens
WHERE email = $1;

-- name: IncrementVerificationAttempts :one
UPDATE verification_tokens
SET attempts = attempts + 1
WHERE email = $1
RETURNING attempts;

-- name: DeleteVerificationToken :exec
DELETE FROM verification_tokens
WHERE email = $1;
