-- Per-account password login lockout.
ALTER TABLE users
    ADD COLUMN failed_login_attempts INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN login_locked_until TIMESTAMPTZ;

-- Per-email verification code send window (codes sent within the hour since send_window_started_at).
ALTER TABLE verification_tokens
    ADD COLUMN send_count INTEGER NOT NULL DEFAULT 1,
    ADD COLUMN send_window_started_at TIMESTAMPTZ NOT NULL DEFAULT NOW();
