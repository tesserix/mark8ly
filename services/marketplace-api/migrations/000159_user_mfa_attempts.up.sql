-- Per-user TOTP attempt limit: a pending MFA challenge must not be
-- brute-forceable. usermfa.Verify reserves an attempt atomically here.
ALTER TABLE user_mfa
    ADD COLUMN IF NOT EXISTS failed_attempts SMALLINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS locked_until    TIMESTAMPTZ;
