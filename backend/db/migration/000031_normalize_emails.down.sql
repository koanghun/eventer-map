-- Emails stay lowercased; only the constraints are removed.
ALTER TABLE verification_tokens DROP CONSTRAINT IF EXISTS verification_tokens_email_normalized;
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_email_normalized;
