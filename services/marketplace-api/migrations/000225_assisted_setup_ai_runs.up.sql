-- AI assisted setup: one request row per run. A store keeps at most one open
-- request and at most one staff ("ask a person") request; an AI run's state
-- (plan, seller edits, report, drafts) lives in ai_state.
BEGIN;
SET LOCAL lock_timeout = '5s';

ALTER TABLE assisted_onboarding_requests
    ADD COLUMN kind TEXT NOT NULL DEFAULT 'staff'
        CONSTRAINT assisted_onboarding_kind_check CHECK (kind IN ('ai', 'staff')),
    ADD COLUMN ai_state JSONB NOT NULL DEFAULT '{}'::jsonb
        CONSTRAINT assisted_onboarding_ai_state_check CHECK (jsonb_typeof(ai_state) = 'object'),
    DROP CONSTRAINT assisted_onboarding_status_check,
    ADD CONSTRAINT assisted_onboarding_status_check
        CHECK (status IN ('draft', 'requested', 'in_progress', 'ready_for_review', 'changes_requested', 'completed',
                          'reading', 'ready_to_check', 'creating', 'failed', 'abandoned'));

-- Existing rows are all staff requests; new drafts are AI runs until the seller asks a person.
ALTER TABLE assisted_onboarding_requests ALTER COLUMN kind SET DEFAULT 'ai';
UPDATE assisted_onboarding_requests SET kind = 'ai' WHERE status = 'draft';

DROP INDEX assisted_onboarding_requests_store_uniq;
CREATE UNIQUE INDEX assisted_onboarding_requests_open_uniq ON assisted_onboarding_requests (store_id)
    WHERE status NOT IN ('completed', 'abandoned') AND archived_at IS NULL AND purged_at IS NULL;
CREATE UNIQUE INDEX assisted_onboarding_requests_staff_uniq ON assisted_onboarding_requests (store_id)
    WHERE kind = 'staff';
CREATE INDEX assisted_onboarding_requests_store_created_idx ON assisted_onboarding_requests (store_id, created_at DESC);

COMMIT;
