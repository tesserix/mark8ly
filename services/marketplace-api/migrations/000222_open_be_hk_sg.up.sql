SET lock_timeout = '5s';
-- Launch list (owner, 24 Dec 2026): Belgium, Hong Kong and Singapore open with
-- Stripe and Easyship once Easyship passed on the UK store (25 Dec). Singapore
-- moves from Ninja Van (never tested) to Easyship. Hong Kong has no sales tax.
INSERT INTO supported_countries (country_code, name, currency_code, region, payment_providers, shipping_carriers, tax_strategy, tax_rate, prices_include_tax)
VALUES ('BE', 'Belgium',   'EUR', 'europe', '{stripe}', '{easyship}', 'flat', 21.00, true),
       ('HK', 'Hong Kong', 'HKD', 'asia',   '{stripe}', '{easyship}', 'flat', 0.00,  false)
ON CONFLICT (country_code) DO NOTHING;

UPDATE supported_countries
   SET is_active = true, payment_providers = '{stripe}', shipping_carriers = '{easyship}',
       tax_strategy = 'flat', tax_rate = 9.00, prices_include_tax = true
 WHERE country_code = 'SG';
