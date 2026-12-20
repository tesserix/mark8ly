BEGIN;
SET LOCAL lock_timeout = '5s';

-- Owner review (#1440): staff send the setup for review; the owner approves
-- (completed) or asks for changes, at most twice. Unanswered reviews are
-- approved after 7 days by the retention worker.
ALTER TABLE assisted_onboarding_requests
    DROP CONSTRAINT assisted_onboarding_status_check,
    ADD CONSTRAINT assisted_onboarding_status_check
        CHECK (status IN ('draft', 'requested', 'in_progress', 'ready_for_review', 'changes_requested', 'completed')),
    ADD COLUMN review_requested_at TIMESTAMPTZ,
    -- [{note, at}], one entry per change round.
    ADD COLUMN change_requests JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD CONSTRAINT assisted_onboarding_change_requests_check
        CHECK (jsonb_typeof(change_requests) = 'array' AND jsonb_array_length(change_requests) <= 2);

CREATE INDEX assisted_onboarding_requests_review_idx
    ON assisted_onboarding_requests (review_requested_at) WHERE status = 'ready_for_review';
COMMIT;
