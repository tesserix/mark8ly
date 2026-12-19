SET lock_timeout = '5s';
CREATE TABLE assisted_onboarding_requests (
    id                 UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID        NOT NULL,
    store_id           UUID        NOT NULL REFERENCES stores(id),
    requested_by       TEXT        NOT NULL,
    status             TEXT        NOT NULL DEFAULT 'draft'
        CONSTRAINT assisted_onboarding_status_check
        CHECK (status IN ('draft', 'requested', 'in_progress', 'completed')),
    merchant_note      TEXT        NOT NULL DEFAULT '',
    staff_note         TEXT        NOT NULL DEFAULT '',
    assignee           TEXT        NOT NULL DEFAULT '',
    template_version   TEXT        NOT NULL DEFAULT '',
    requested_at       TIMESTAMPTZ,
    slack_notified_at  TIMESTAMPTZ,
    consent_at         TIMESTAMPTZ,
    consent_by         TEXT        NOT NULL DEFAULT '',
    consent_version    TEXT        NOT NULL DEFAULT '',
    completed_at       TIMESTAMPTZ,
    archived_at        TIMESTAMPTZ,
    purged_at          TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX assisted_onboarding_requests_store_uniq ON assisted_onboarding_requests (store_id);
CREATE INDEX assisted_onboarding_requests_status_idx ON assisted_onboarding_requests (status, requested_at DESC);
CREATE INDEX assisted_onboarding_requests_retention_idx ON assisted_onboarding_requests (completed_at, archived_at) WHERE purged_at IS NULL;
CREATE INDEX assisted_onboarding_requests_tenant_idx ON assisted_onboarding_requests (tenant_id);

CREATE TABLE assisted_onboarding_files (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    request_id    UUID        NOT NULL REFERENCES assisted_onboarding_requests(id) ON DELETE CASCADE,
    relative_path TEXT        NOT NULL,
    storage_key   TEXT        NOT NULL,
    content_type  TEXT        NOT NULL,
    size_bytes    BIGINT      NOT NULL DEFAULT 0 CHECK (size_bytes >= 0),
    uploaded_at   TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT assisted_onboarding_files_path_uniq UNIQUE (request_id, relative_path)
);
RESET lock_timeout;
