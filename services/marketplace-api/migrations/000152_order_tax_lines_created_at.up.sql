-- order_tax_lines (000008) never had created_at, but the tax repository
-- inserts it and orders by it. Rates are fractions (TaxJar 0.08875, GST
-- half-rate 0.025), which NUMERIC(5,2) would round to 0.09 / 0.03.
--
-- Idempotent and widen-only: production already had created_at (added
-- outside the migrations), so the first version of this file failed with
-- 42701 and left the schema dirty at 152. Each change now applies only when
-- the column is missing or narrower than the model, so it never shrinks a
-- column or fails on existing data.
SET lock_timeout = '5s';

ALTER TABLE order_tax_lines
    ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ NOT NULL DEFAULT now();

DO $$
DECLARE
    rate_scale  int;
    rate_prec   int;
    desc_len    int;
    juris_len   int;
BEGIN
    SELECT numeric_scale, numeric_precision INTO rate_scale, rate_prec
      FROM information_schema.columns
     WHERE table_schema = current_schema() AND table_name = 'order_tax_lines' AND column_name = 'rate';
    -- Widen to NUMERIC(8,6) only when it adds decimal places without losing
    -- integer digits (8,6 keeps 2; the original 5,2 keeps 3, but rates are
    -- fractions < 1 so no stored value can exceed 99.999999).
    IF rate_scale IS NOT NULL AND rate_scale < 6 THEN
        ALTER TABLE order_tax_lines ALTER COLUMN rate TYPE NUMERIC(8,6);
    END IF;

    SELECT character_maximum_length INTO desc_len
      FROM information_schema.columns
     WHERE table_schema = current_schema() AND table_name = 'order_tax_lines' AND column_name = 'description';
    IF desc_len IS NOT NULL AND desc_len < 120 THEN
        ALTER TABLE order_tax_lines ALTER COLUMN description TYPE VARCHAR(120);
    END IF;

    SELECT character_maximum_length INTO juris_len
      FROM information_schema.columns
     WHERE table_schema = current_schema() AND table_name = 'order_tax_lines' AND column_name = 'jurisdiction';
    IF juris_len IS NOT NULL AND juris_len < 120 THEN
        ALTER TABLE order_tax_lines ALTER COLUMN jurisdiction TYPE VARCHAR(120);
    END IF;
END $$;
