SET lock_timeout = '5s';
DROP INDEX IF EXISTS support_tickets_slack_pending;
ALTER TABLE support_tickets
  DROP COLUMN IF EXISTS slack_notified_at,
  DROP COLUMN IF EXISTS slack_attempts,
  DROP COLUMN IF EXISTS slack_available_at,
  DROP COLUMN IF EXISTS kind;
RESET lock_timeout;
