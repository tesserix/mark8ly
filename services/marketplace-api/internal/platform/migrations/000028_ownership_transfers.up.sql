-- 000028 — store ownership transfers (#1699).
--
-- One row per attempt by a tenant's owner to hand the tenant to one of its
-- admins. awaiting_code: the owner has been emailed a 6-digit code to
-- confirm. pending: confirmed, the new owner has been emailed an accept
-- link. The swap of tenants.owner_* happens on accept.
--
-- code_hash is a bcrypt hash; token_hash is sha256(raw token). Neither raw
-- value is ever stored.
BEGIN;

CREATE TABLE ownership_transfers (
    id              UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID         NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    from_user_id    VARCHAR(128) NOT NULL,
    from_email      VARCHAR(320) NOT NULL,
    to_user_id      VARCHAR(128) NOT NULL,
    to_email        VARCHAR(320) NOT NULL,
    status          VARCHAR(20)  NOT NULL,
    code_hash       VARCHAR(100) NOT NULL,
    code_attempts   INT          NOT NULL DEFAULT 0,
    code_expires_at TIMESTAMPTZ  NOT NULL,
    token_hash      CHAR(64),
    expires_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    decided_at      TIMESTAMPTZ,

    CONSTRAINT ownership_transfers_status_valid
        CHECK (status IN ('awaiting_code', 'pending', 'accepted', 'cancelled', 'expired'))
);

CREATE UNIQUE INDEX ownership_transfers_token_hash ON ownership_transfers (token_hash)
    WHERE token_hash IS NOT NULL;

-- A tenant can have at most one transfer in flight.
CREATE UNIQUE INDEX ownership_transfers_one_active ON ownership_transfers (tenant_id)
    WHERE status IN ('awaiting_code', 'pending');

COMMIT;
