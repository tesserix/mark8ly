-- Cognito sign-in (IDENTITY_PROVIDER=cognito): links a Cognito user (sub) in a
-- pool to the mark8ly user id that roles and memberships are keyed by. A new
-- user's id is its sub; a migrated user keeps its old id.
-- Idempotent, as prod has drifted from the migration files before (000152).
SET lock_timeout = '5s';

CREATE TABLE IF NOT EXISTS auth_identities (
    cognito_sub text        PRIMARY KEY,
    pool        text        NOT NULL,
    user_id     text        NOT NULL,
    email       text        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS auth_identities_pool_email_idx ON auth_identities (pool, lower(email));
