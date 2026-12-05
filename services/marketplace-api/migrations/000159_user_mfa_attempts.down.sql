ALTER TABLE user_mfa DROP COLUMN IF EXISTS locked_until, DROP COLUMN IF EXISTS failed_attempts;
