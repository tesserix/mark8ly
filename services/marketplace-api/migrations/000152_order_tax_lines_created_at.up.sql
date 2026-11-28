-- order_tax_lines (000008) never had created_at, but the tax repository
-- inserts it and orders by it, so every SaveTaxLines failed and no order
-- ever persisted tax lines. Also widen the columns to the model's sizes:
-- rates are fractions (TaxJar 0.08875, GST half-rate 0.025), which
-- NUMERIC(5,2) would round to 0.09 / 0.03.
ALTER TABLE order_tax_lines
    ADD COLUMN created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ALTER COLUMN rate TYPE NUMERIC(8,6),
    ALTER COLUMN description TYPE VARCHAR(120),
    ALTER COLUMN jurisdiction TYPE VARCHAR(120);
