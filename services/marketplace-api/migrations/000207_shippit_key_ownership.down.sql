SET lock_timeout = '5s';
ALTER TABLE shipping_connection_grants DROP COLUMN key_fingerprint;
RESET lock_timeout;
