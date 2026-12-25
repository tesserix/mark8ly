SET lock_timeout = '5s';
DELETE FROM supported_countries WHERE country_code IN ('BE', 'HK');
UPDATE supported_countries
   SET is_active = false, payment_providers = '{stripe,paypal}', shipping_carriers = '{ninjavan}', prices_include_tax = false
 WHERE country_code = 'SG';
