BEGIN;
DROP TABLE IF EXISTS assisted_onboarding_ai_grants;
DROP INDEX IF EXISTS assisted_onboarding_requests_counted_idx;
ALTER TABLE assisted_onboarding_requests DROP COLUMN IF EXISTS ai_counted_at;
COMMIT;
