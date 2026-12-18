SET lock_timeout = '5s';
ALTER TABLE shipping_connection_grants ADD COLUMN key_fingerprint bytea
  CHECK (key_fingerprint IS NULL OR octet_length(key_fingerprint) = 32);
CREATE UNIQUE INDEX shippit_key_ownership ON shipping_connection_grants(mode, key_fingerprint)
  WHERE key_fingerprint IS NOT NULL;
RESET lock_timeout;
