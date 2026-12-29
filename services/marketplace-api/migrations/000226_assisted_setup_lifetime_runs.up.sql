-- AI setup: a store gets 3 runs for life, where a run counts once it reaches Check
-- (ai_counted_at). Staff can grant more; each grant is a row, so who gave what is kept.
BEGIN;
SET LOCAL lock_timeout = '5s';

ALTER TABLE assisted_onboarding_requests ADD COLUMN ai_counted_at TIMESTAMPTZ;

-- Runs that already reached Check count. A plan or a Create report is only written from Check on.
UPDATE assisted_onboarding_requests
   SET ai_counted_at = COALESCE(requested_at, created_at)
 WHERE ai_state ? 'plan' OR ai_state ? 'report' OR status IN ('ready_to_check', 'creating');

CREATE INDEX assisted_onboarding_requests_counted_idx ON assisted_onboarding_requests (store_id)
    WHERE ai_counted_at IS NOT NULL;

CREATE TABLE assisted_onboarding_ai_grants (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  UUID NOT NULL,
    store_id   UUID NOT NULL REFERENCES stores(id) ON DELETE CASCADE,
    runs       INT  NOT NULL CONSTRAINT assisted_onboarding_ai_grants_runs_check CHECK (runs BETWEEN 1 AND 10),
    granted_by TEXT NOT NULL DEFAULT '',
    note       TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX assisted_onboarding_ai_grants_store_idx ON assisted_onboarding_ai_grants (store_id);

COMMIT;
