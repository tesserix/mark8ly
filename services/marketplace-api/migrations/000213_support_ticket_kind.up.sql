-- Merchants can send Tesserix a feature request; it is a support ticket of its
-- own kind, posted once to the support Slack channel. slack_available_at is set
-- only for feature requests, so ordinary tickets are never queued.
SET lock_timeout = '5s';
ALTER TABLE support_tickets
  ADD COLUMN kind VARCHAR(20) NOT NULL DEFAULT 'support'
    CONSTRAINT support_tickets_kind_check CHECK (kind IN ('support', 'feature_request')),
  ADD COLUMN slack_available_at TIMESTAMPTZ,
  ADD COLUMN slack_attempts INT NOT NULL DEFAULT 0,
  ADD COLUMN slack_notified_at TIMESTAMPTZ;
CREATE INDEX support_tickets_slack_pending ON support_tickets (slack_available_at)
  WHERE slack_available_at IS NOT NULL AND slack_notified_at IS NULL;
RESET lock_timeout;
