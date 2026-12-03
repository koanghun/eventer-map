-- Emails are stored trimmed and lowercased (service.normalizeEmail) so lookups are case-insensitive.

-- Verification codes live 5 minutes; drop non-canonical ones instead of merging (users request a new code).
DELETE FROM verification_tokens WHERE email <> lower(trim(email));

-- Aborts the whole migration (users_email_key) if two accounts differ only by case or spaces;
-- resolve those by hand first.
UPDATE users SET email = lower(trim(email)) WHERE email <> lower(trim(email));

ALTER TABLE users ADD CONSTRAINT users_email_normalized CHECK (email = lower(trim(email)));
ALTER TABLE verification_tokens ADD CONSTRAINT verification_tokens_email_normalized CHECK (email = lower(trim(email)));
