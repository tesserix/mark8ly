-- Run after every copy of prod data into a non-production stage, as the master user.
-- Development must never charge a real card or call a merchant's systems.
\set ON_ERROR_STOP on
BEGIN;
WITH u AS (UPDATE payment_gateway_configs SET is_active = false WHERE mode = 'live' AND is_active RETURNING 1)
SELECT 'live payment configs switched off' AS what, count(*) FROM u;
WITH u AS (UPDATE webhook_subscriptions SET enabled = false WHERE enabled RETURNING 1)
SELECT 'merchant webhooks switched off' AS what, count(*) FROM u;
COMMIT;
