-- Google sign-in (Cognito stack): each shopper handoff code's jti is claimed
-- here on redeem, so a code works once. No email or user id: the code itself
-- carries those, sealed. Rows are swept an hour after expiry on insert.
-- Idempotent, as prod has drifted from the migration files before (000152).
SET lock_timeout = '5s';

CREATE TABLE IF NOT EXISTS google_handoff_codes (
    jti        text        PRIMARY KEY,
    expires_at timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS google_handoff_codes_expires_at_idx ON google_handoff_codes (expires_at);
