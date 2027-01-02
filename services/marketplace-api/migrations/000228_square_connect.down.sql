SET lock_timeout = '5s';
UPDATE supported_countries
   SET payment_providers = array_remove(payment_providers, 'square')
 WHERE country_code IN ('AU','CA','ES','FR','GB','IE','US');
DELETE FROM payment_gateway_configs WHERE provider = 'square';
DROP INDEX IF EXISTS payment_gateway_configs_square_merchant_uniq;
ALTER TABLE payment_gateway_configs
    DROP COLUMN IF EXISTS token_refreshed_at,
    DROP COLUMN IF EXISTS square_merchant_id;
