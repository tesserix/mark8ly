SET lock_timeout = '5s';
-- Offer PayPal again. 000121 withdrew it because checkout, capture and webhooks
-- had never worked against a real account; they now do (redirect to PayPal,
-- server-side capture on return, webhooks checked by reading the order back).
--
-- Only in the open store countries where PayPal takes domestic payments, which
-- is all of them but India: PayPal stopped domestic payments for Indian
-- merchants in 2021. Keep in step with PayPalGateway.SupportedCountries.
-- Appended, so each country's preferred (pre-selected) gateway is unchanged.
UPDATE supported_countries
   SET payment_providers = array_append(payment_providers, 'paypal')
 WHERE country_code IN ('AU','CA','DE','ES','FR','GB','IE','IT','NL','NZ','US')
   AND NOT ('paypal' = ANY(payment_providers));
