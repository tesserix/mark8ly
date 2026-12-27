BEGIN;
SET LOCAL lock_timeout = '5s';
-- Rolling back removes AI runs: the old schema allows one request per store.
DELETE FROM assisted_onboarding_requests WHERE kind = 'ai' AND status <> 'draft';
DELETE FROM assisted_onboarding_requests r WHERE kind = 'ai'
    AND EXISTS (SELECT 1 FROM assisted_onboarding_requests s WHERE s.store_id = r.store_id AND s.kind = 'staff');
DROP INDEX assisted_onboarding_requests_store_created_idx;
DROP INDEX assisted_onboarding_requests_staff_uniq;
DROP INDEX assisted_onboarding_requests_open_uniq;
CREATE UNIQUE INDEX assisted_onboarding_requests_store_uniq ON assisted_onboarding_requests (store_id);
ALTER TABLE assisted_onboarding_requests
    DROP CONSTRAINT assisted_onboarding_status_check,
    ADD CONSTRAINT assisted_onboarding_status_check
        CHECK (status IN ('draft', 'requested', 'in_progress', 'ready_for_review', 'changes_requested', 'completed')),
    DROP COLUMN ai_state,
    DROP COLUMN kind;
COMMIT;
