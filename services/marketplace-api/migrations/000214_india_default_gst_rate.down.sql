SET lock_timeout = '5s';
UPDATE supported_countries SET tax_rate = NULL WHERE country_code = 'IN' AND tax_rate = 18.00;
