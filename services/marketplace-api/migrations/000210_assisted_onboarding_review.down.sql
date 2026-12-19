BEGIN;
SET LOCAL lock_timeout = '5s';
DROP INDEX assisted_onboarding_requests_review_idx;
-- Requests under review go back to staff; the owner notes are dropped.
UPDATE assisted_onboarding_requests SET status = 'in_progress', updated_at = now()
WHERE status IN ('ready_for_review', 'changes_requested');
ALTER TABLE assisted_onboarding_requests
    DROP CONSTRAINT assisted_onboarding_change_requests_check,
    DROP COLUMN change_requests,
    DROP COLUMN review_requested_at,
    DROP CONSTRAINT assisted_onboarding_status_check,
    ADD CONSTRAINT assisted_onboarding_status_check
        CHECK (status IN ('draft', 'requested', 'in_progress', 'completed'));
COMMIT;
