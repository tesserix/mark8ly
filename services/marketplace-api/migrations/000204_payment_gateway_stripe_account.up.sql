-- Stripe Connect: a seller who connects by OAuth has a connected account id
-- and no keys of their own (Mark8ly calls Stripe with the platform key and the
-- Stripe-Account header). api_key_encrypted already defaults to '' for them
-- through the application; it stays NOT NULL.
SET lock_timeout = '5s';

ALTER TABLE payment_gateway_configs
    ADD COLUMN IF NOT EXISTS stripe_account_id varchar(64);

-- One store per connected account, so a Connect webhook routes to one store.
CREATE UNIQUE INDEX IF NOT EXISTS payment_gateway_configs_stripe_account_uniq
    ON payment_gateway_configs (stripe_account_id)
    WHERE stripe_account_id IS NOT NULL;
