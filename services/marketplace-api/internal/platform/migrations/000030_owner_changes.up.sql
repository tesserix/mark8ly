-- 000030 — co-owner grants and revocations awaiting a code (#1565).
--
-- An owner adds or removes a co-owner by entering a 6-digit code emailed to
-- them. One row per attempt; the role change happens on a correct code.
-- code_hash is a bcrypt hash; the raw code is never stored.
BEGIN;

CREATE TABLE owner_changes (
    id              UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID         NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    action          VARCHAR(10)  NOT NULL,
    actor_user_id   VARCHAR(128) NOT NULL,
    actor_email     VARCHAR(320) NOT NULL,
    target_user_id  VARCHAR(128) NOT NULL,
    target_email    VARCHAR(320) NOT NULL,
    status          VARCHAR(20)  NOT NULL,
    code_hash       VARCHAR(100) NOT NULL,
    code_attempts   INT          NOT NULL DEFAULT 0,
    code_expires_at TIMESTAMPTZ  NOT NULL,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    decided_at      TIMESTAMPTZ,

    CONSTRAINT owner_changes_action_valid CHECK (action IN ('grant', 'revoke')),
    CONSTRAINT owner_changes_status_valid CHECK (status IN ('awaiting_code', 'done', 'cancelled'))
);

-- One change awaiting its code per tenant at a time.
CREATE UNIQUE INDEX owner_changes_one_active ON owner_changes (tenant_id)
    WHERE status = 'awaiting_code';

-- Same grant as 000029, explicitly: whoever can read tenants gets DML here.
DO $$
DECLARE r text;
BEGIN
    FOR r IN
        SELECT DISTINCT grantee FROM information_schema.role_table_grants
        WHERE table_schema = current_schema() AND table_name = 'tenants'
          AND privilege_type = 'SELECT' AND grantee NOT IN ('PUBLIC', current_user)
    LOOP
        EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON owner_changes TO %I', r);
    END LOOP;
END $$;

COMMIT;
