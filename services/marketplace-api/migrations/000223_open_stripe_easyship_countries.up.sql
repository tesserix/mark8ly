SET lock_timeout = '5s';
-- Owner, 26 Dec 2026: open every country where Stripe supports sellers and
-- Easyship ships from, with the seller linking their own courier in Easyship.
-- Standard VAT/GST rates as of Dec 2026, included in shelf prices. Malaysia's
-- SST is charged by manufacturers, not retailers, so stores add no tax there.
-- Thailand and Malaysia move from Ninja Van (never tested) to Easyship.
INSERT INTO supported_countries (country_code, name, currency_code, region, payment_providers, shipping_carriers, tax_strategy, tax_rate, prices_include_tax)
VALUES
    ('AT', 'Austria', 'EUR', 'europe', '{stripe}', '{easyship}', 'flat', 20.00, true),
    ('BG', 'Bulgaria', 'EUR', 'europe', '{stripe}', '{easyship}', 'flat', 20.00, true),
    ('HR', 'Croatia', 'EUR', 'europe', '{stripe}', '{easyship}', 'flat', 25.00, true),
    ('CY', 'Cyprus', 'EUR', 'europe', '{stripe}', '{easyship}', 'flat', 19.00, true),
    ('CZ', 'Czech Republic', 'CZK', 'europe', '{stripe}', '{easyship}', 'flat', 21.00, true),
    ('DK', 'Denmark', 'DKK', 'europe', '{stripe}', '{easyship}', 'flat', 25.00, true),
    ('EE', 'Estonia', 'EUR', 'europe', '{stripe}', '{easyship}', 'flat', 24.00, true),
    ('FI', 'Finland', 'EUR', 'europe', '{stripe}', '{easyship}', 'flat', 25.50, true),
    ('GR', 'Greece', 'EUR', 'europe', '{stripe}', '{easyship}', 'flat', 24.00, true),
    ('HU', 'Hungary', 'HUF', 'europe', '{stripe}', '{easyship}', 'flat', 27.00, true),
    ('LV', 'Latvia', 'EUR', 'europe', '{stripe}', '{easyship}', 'flat', 21.00, true),
    ('LT', 'Lithuania', 'EUR', 'europe', '{stripe}', '{easyship}', 'flat', 21.00, true),
    ('LU', 'Luxembourg', 'EUR', 'europe', '{stripe}', '{easyship}', 'flat', 17.00, true),
    ('MT', 'Malta', 'EUR', 'europe', '{stripe}', '{easyship}', 'flat', 18.00, true),
    ('NO', 'Norway', 'NOK', 'europe', '{stripe}', '{easyship}', 'flat', 25.00, true),
    ('PL', 'Poland', 'PLN', 'europe', '{stripe}', '{easyship}', 'flat', 23.00, true),
    ('PT', 'Portugal', 'EUR', 'europe', '{stripe}', '{easyship}', 'flat', 23.00, true),
    ('RO', 'Romania', 'RON', 'europe', '{stripe}', '{easyship}', 'flat', 21.00, true),
    ('SK', 'Slovakia', 'EUR', 'europe', '{stripe}', '{easyship}', 'flat', 23.00, true),
    ('SI', 'Slovenia', 'EUR', 'europe', '{stripe}', '{easyship}', 'flat', 22.00, true),
    ('SE', 'Sweden', 'SEK', 'europe', '{stripe}', '{easyship}', 'flat', 25.00, true),
    ('CH', 'Switzerland', 'CHF', 'europe', '{stripe}', '{easyship}', 'flat', 8.10, true),
    ('MX', 'Mexico', 'MXN', 'americas', '{stripe}', '{easyship}', 'flat', 16.00, true),
    ('JP', 'Japan', 'JPY', 'asia', '{stripe}', '{easyship}', 'flat', 10.00, true),
    ('AE', 'United Arab Emirates', 'AED', 'middle_east', '{stripe}', '{easyship}', 'flat', 5.00, true)
ON CONFLICT (country_code) DO NOTHING;

UPDATE supported_countries
   SET is_active = true, payment_providers = '{stripe}', shipping_carriers = '{easyship}', tax_strategy = 'flat',
       tax_rate = CASE country_code WHEN 'TH' THEN 7.00 ELSE 0.00 END,
       prices_include_tax = (country_code = 'TH')
 WHERE country_code IN ('TH', 'MY');
