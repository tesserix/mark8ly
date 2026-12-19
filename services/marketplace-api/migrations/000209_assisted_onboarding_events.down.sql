BEGIN;
SET LOCAL lock_timeout = '5s';
DROP TRIGGER assisted_onboarding_submitted ON assisted_onboarding_requests;
DROP FUNCTION assisted_onboarding_capture();
DROP TABLE assisted_onboarding_events;
COMMIT;
