-- New Zealand is offered at sign-up (ShipEngine ships there, shipping zones in
-- 000074) and taxed as GST, but had no supported_countries row, so an NZ store
-- had no currency, tax rate or payment providers at checkout. 15% is NZ's GST.
INSERT INTO supported_countries (country_code, name, currency_code, region, payment_providers, shipping_carriers, tax_strategy, tax_rate)
VALUES ('NZ', 'New Zealand', 'NZD', 'oceania', '{stripe}', '{shipengine}', 'flat', 15.00)
ON CONFLICT (country_code) DO NOTHING;
