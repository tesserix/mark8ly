-- Seller sign-in in marketplace-api (AUTH_ROUTES_ENABLED): auth-bff's
-- user_sessions, user_mfa and user_email_otp tables, column for column
-- (auth-bff migrations 0002-0005). Idempotent, as prod has drifted from the
-- migration files before (000152).
SET lock_timeout = '5s';

-- Active sessions for the admin "Active sessions" UI and new-device
-- detection. Revoked rows are kept for a short audit history.
CREATE TABLE IF NOT EXISTS user_sessions (
    id             UUID        PRIMARY KEY,
    user_id        TEXT        NOT NULL,
    tenant_id      TEXT        NOT NULL,
    device         TEXT        NOT NULL DEFAULT '',
    ip_address     TEXT        NOT NULL DEFAULT '',
    user_agent     TEXT        NOT NULL DEFAULT '',
    last_active_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at     TIMESTAMPTZ,
    -- SHA-256 of the user agent; '' never matches.
    fingerprint    TEXT        NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS user_sessions_user_active_idx
    ON user_sessions (user_id, revoked_at)
    WHERE revoked_at IS NULL;

CREATE INDEX IF NOT EXISTS user_sessions_user_fingerprint_idx
    ON user_sessions (user_id, fingerprint)
    WHERE fingerprint <> '';

-- TOTP enrolment, one row per user. The secret is AES-GCM encrypted with
-- SESSION_ENCRYPT_KEY, never plaintext; enabled flips true only after the
-- user proves possession with a valid code.
CREATE TABLE IF NOT EXISTS user_mfa (
    user_id       TEXT        PRIMARY KEY,
    secret_enc    BYTEA       NOT NULL,
    enabled       BOOLEAN     NOT NULL DEFAULT FALSE,
    verified_at   TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Email one-time sign-in codes, one row per challenge, kept after use so
-- the rate limiter can count them. code_hash is HMAC-SHA256 over
-- (email, code) keyed by EMAIL_OTP_PEPPER, never the plaintext code.
CREATE TABLE IF NOT EXISTS user_email_otp (
    id          UUID        PRIMARY KEY,
    email       TEXT        NOT NULL,
    code_hash   BYTEA       NOT NULL,
    ip_address  TEXT        NOT NULL DEFAULT '',
    attempts    SMALLINT    NOT NULL DEFAULT 0,
    expires_at  TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT user_email_otp_attempts_sane CHECK (attempts >= 0 AND attempts <= 100)
);

CREATE INDEX IF NOT EXISTS user_email_otp_email_created_idx
    ON user_email_otp (email, created_at DESC);

CREATE INDEX IF NOT EXISTS user_email_otp_expires_idx
    ON user_email_otp (expires_at);
