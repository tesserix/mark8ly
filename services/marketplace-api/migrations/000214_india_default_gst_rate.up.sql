SET lock_timeout = '5s';
-- India had no country default, so a product without its own GST rate was
-- taxed at 0%. 18% is the standard GST rate; a product's own rate still wins.
UPDATE supported_countries SET tax_rate = 18.00 WHERE country_code = 'IN' AND tax_rate IS NULL;
