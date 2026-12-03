ALTER TABLE verification_tokens
    DROP COLUMN IF EXISTS send_window_started_at,
    DROP COLUMN IF EXISTS send_count;

ALTER TABLE users
    DROP COLUMN IF EXISTS login_locked_until,
    DROP COLUMN IF EXISTS failed_login_attempts;
