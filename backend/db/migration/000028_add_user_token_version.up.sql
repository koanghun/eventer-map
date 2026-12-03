-- Refresh tokens embed this value; bumping it revokes every refresh token of the user.
ALTER TABLE users ADD COLUMN token_version INTEGER NOT NULL DEFAULT 0;
