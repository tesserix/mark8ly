-- Lossy: rate rounds back to 2 decimals (0.08875 -> 0.09), and the varchar
-- narrowing errors if any description/jurisdiction exceeds 100 chars.
ALTER TABLE order_tax_lines
    DROP COLUMN created_at,
    ALTER COLUMN rate TYPE NUMERIC(5,2),
    ALTER COLUMN description TYPE VARCHAR(100),
    ALTER COLUMN jurisdiction TYPE VARCHAR(100);
