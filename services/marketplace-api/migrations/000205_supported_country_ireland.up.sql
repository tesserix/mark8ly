-- Ireland was accepted at sign-up and by tax, EU VAT and shipping (000074),
-- but had no supported_countries row, so an Irish store had no currency,
-- tax rate or payment providers at checkout. Same shape as its EU peers;
-- 23% is Ireland's standard VAT rate.
INSERT INTO supported_countries (country_code, name, currency_code, region, payment_providers, shipping_carriers, tax_strategy, tax_rate)
VALUES ('IE', 'Ireland', 'EUR', 'europe', '{stripe}', '{shipengine}', 'flat', 23.00)
ON CONFLICT (country_code) DO NOTHING;
