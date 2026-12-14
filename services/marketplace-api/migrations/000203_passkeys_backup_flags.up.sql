-- WebAuthn backup flags per passkey: eligibility is fixed at registration and
-- checked on every sign-in; state may change and is refreshed on use.
SET lock_timeout = '5s';

ALTER TABLE passkeys
    ADD COLUMN IF NOT EXISTS backup_eligible boolean NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS backup_state boolean NOT NULL DEFAULT false;
