-- Google signups used to get their email as the public nickname.
UPDATE users
SET display_name = 'user_' || substr(md5(random()::text || id::text), 1, 8),
    updated_at = NOW()
WHERE google_id IS NOT NULL
  AND email IS NOT NULL
  AND display_name = email;
