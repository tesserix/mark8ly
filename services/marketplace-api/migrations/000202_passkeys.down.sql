SET lock_timeout = '5s';

DROP INDEX IF EXISTS user_sessions_user_passkey_idx;
ALTER TABLE IF EXISTS user_sessions DROP COLUMN IF EXISTS passkey_id;
DROP TABLE IF EXISTS passkey_challenges;
DROP TABLE IF EXISTS passkeys;
