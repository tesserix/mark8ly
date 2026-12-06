-- Roles in Postgres (AUTHZ_BACKEND=postgres): the direct role tuples that
-- OpenFGA held. Derived relations stay in code (internal/authz/pg), and a
-- store's parent tenant is stores.tenant_id, so there is no parent table.
-- No FK on tenant_id: tenants live in the platform schema.
-- Idempotent, as prod has drifted from the migration files before (000152).
SET lock_timeout = '5s';

CREATE TABLE IF NOT EXISTS tenant_members (
    tenant_id  uuid        NOT NULL,
    user_id    text        NOT NULL,
    role       text        NOT NULL CHECK (role IN ('owner', 'admin', 'staff', 'viewer', 'cashier')),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, user_id, role)
);
CREATE INDEX IF NOT EXISTS tenant_members_user_idx ON tenant_members (user_id);

CREATE TABLE IF NOT EXISTS store_members (
    store_id uuid NOT NULL,
    user_id  text NOT NULL,
    role     text NOT NULL CHECK (role IN ('owner', 'manager', 'staff', 'viewer')),
    PRIMARY KEY (store_id, user_id, role)
);
