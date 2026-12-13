-- Refuse narrowing while connection selections exist; never truncate them.
SET lock_timeout = '5s';
ALTER TABLE orders ALTER COLUMN shipping_service TYPE varchar(40);
RESET lock_timeout;
