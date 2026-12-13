-- Preserve connection + carrier + service identity for checkout and labels.
-- Widening is compatible with existing writers; no row values are rewritten.
SET lock_timeout = '5s';
ALTER TABLE orders ALTER COLUMN shipping_service TYPE text;
RESET lock_timeout;
