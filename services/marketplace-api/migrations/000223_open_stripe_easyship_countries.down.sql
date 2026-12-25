SET lock_timeout = '5s';
DELETE FROM supported_countries WHERE country_code IN ('AT','BG','HR','CY','CZ','DK','EE','FI','GR','HU','LV','LT','LU','MT','NO','PL','PT','RO','SK','SI','SE','CH','MX','JP','AE');
UPDATE supported_countries
   SET is_active = false, payment_providers = '{stripe,paypal}', shipping_carriers = '{ninjavan}',
       tax_rate = CASE country_code WHEN 'TH' THEN 7.00 ELSE 8.00 END, prices_include_tax = false
 WHERE country_code IN ('TH', 'MY');
