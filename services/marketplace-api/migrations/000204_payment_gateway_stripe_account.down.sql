SET lock_timeout = '5s';
DROP INDEX IF EXISTS payment_gateway_configs_stripe_account_uniq;
ALTER TABLE payment_gateway_configs DROP COLUMN IF EXISTS stripe_account_id;
