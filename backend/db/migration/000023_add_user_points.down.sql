DROP TABLE IF EXISTS user_point_ledger;

ALTER TABLE users
    DROP COLUMN IF EXISTS tokens,
    DROP COLUMN IF EXISTS experience;
