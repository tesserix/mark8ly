-- Passkey sign-in: credentials, single-use WebAuthn challenges, and the
-- passkey a session was opened with (no FK: sessions are revoked before the
-- passkey row goes). Idempotent, as prod has drifted before.
SET lock_timeout = '5s';

CREATE TABLE IF NOT EXISTS passkeys (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       text        NOT NULL,
    credential_id bytea       NOT NULL UNIQUE,
    public_key    bytea       NOT NULL,
    sign_count    bigint      NOT NULL DEFAULT 0,
    aaguid        bytea,
    transports    text[]      NOT NULL DEFAULT '{}',
    name          text        NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    last_used_at  timestamptz
);
CREATE INDEX IF NOT EXISTS passkeys_user_id_idx ON passkeys (user_id);

CREATE TABLE IF NOT EXISTS passkey_challenges (
    id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    kind         text        NOT NULL CHECK (kind IN ('register','login')),
    user_id      text,
    origin       text        NOT NULL,
    session_data jsonb       NOT NULL,
    expires_at   timestamptz NOT NULL,
    used_at      timestamptz
);
CREATE INDEX IF NOT EXISTS passkey_challenges_expires_at_idx ON passkey_challenges (expires_at);

ALTER TABLE user_sessions ADD COLUMN IF NOT EXISTS passkey_id uuid;
CREATE INDEX IF NOT EXISTS user_sessions_user_passkey_idx ON user_sessions (user_id, passkey_id);
