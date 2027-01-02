-- Connect with Square: a seller approves Mark8ly in Square (OAuth). The row keeps
-- the seller's access token in api_key_encrypted and refresh token in
-- secret_key_encrypted, like other provider keys. square_merchant_id routes the
-- platform webhook to the store; token_refreshed_at drives the renewal sweep
-- (Square tokens expire after 30 days and Square asks for renewal every 7).
SET lock_timeout = '5s';

ALTER TABLE payment_gateway_configs
    ADD COLUMN IF NOT EXISTS square_merchant_id varchar(64),
    ADD COLUMN IF NOT EXISTS token_refreshed_at timestamptz;

-- One store per Square account, so a webhook routes to one store.
CREATE UNIQUE INDEX IF NOT EXISTS payment_gateway_configs_square_merchant_uniq
    ON payment_gateway_configs (square_merchant_id)
    WHERE square_merchant_id IS NOT NULL;

-- Offered in the open store countries where Square takes online payments.
-- Keep in step with SquareGateway.SupportedCountries. Appended, so each
-- country's preferred (pre-selected) gateway is unchanged.
UPDATE supported_countries
   SET payment_providers = array_append(payment_providers, 'square')
 WHERE country_code IN ('AU','CA','ES','FR','GB','IE','US')
   AND NOT ('square' = ANY(payment_providers));
