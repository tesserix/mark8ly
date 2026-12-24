SET lock_timeout = '5s';
ALTER TABLE orders DROP COLUMN IF EXISTS tax_inclusive;
ALTER TABLE supported_countries DROP COLUMN IF EXISTS prices_include_tax;
