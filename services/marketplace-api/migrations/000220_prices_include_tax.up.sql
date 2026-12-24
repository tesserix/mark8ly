SET lock_timeout = '5s';
-- F153: in VAT/GST countries the shelf price includes the tax, so checkout
-- shows "Includes GST" instead of adding it. Canada quotes prices before GST,
-- so it stays exclusive; US (taxjar) and IN (india_gst) are unchanged.
ALTER TABLE supported_countries
    ADD COLUMN IF NOT EXISTS prices_include_tax BOOLEAN NOT NULL DEFAULT false;
UPDATE supported_countries SET prices_include_tax = true
 WHERE tax_strategy = 'flat' AND country_code <> 'CA';

-- Whether the order's tax_total is inside its prices (true) or added on top.
-- Existing orders were all priced exclusive, so false is correct for them.
ALTER TABLE orders
    ADD COLUMN IF NOT EXISTS tax_inclusive BOOLEAN NOT NULL DEFAULT false;
