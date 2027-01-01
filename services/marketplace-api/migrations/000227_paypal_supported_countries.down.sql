SET lock_timeout = '5s';
UPDATE supported_countries
   SET payment_providers = array_remove(payment_providers, 'paypal')
 WHERE country_code IN ('AU','CA','DE','ES','FR','GB','IE','IT','NL','NZ','US');
