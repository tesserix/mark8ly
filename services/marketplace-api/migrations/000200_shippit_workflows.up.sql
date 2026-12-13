SET lock_timeout = '5s';
CREATE TABLE shipping_connection_grants (
 id uuid PRIMARY KEY,
 tenant_id uuid NOT NULL,
 store_id uuid NOT NULL REFERENCES stores(id) ON DELETE CASCADE,
 warehouse_id uuid NOT NULL REFERENCES warehouses(id),
 actor_id uuid NOT NULL,
 mode text NOT NULL CHECK (mode = 'test'),
 status text NOT NULL,
 expires_at timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX shipping_connection_one_provisioner ON shipping_connection_grants (tenant_id,store_id) WHERE status IN ('verifying','reconciliation_required');
CREATE INDEX shipping_connection_grants_store ON shipping_connection_grants (tenant_id,store_id,created_at);
CREATE UNIQUE INDEX shippit_remote_identity ON shipments(store_id,carrier,tracking_number) WHERE carrier='shippit';
CREATE TABLE shippit_commands (
 id uuid PRIMARY KEY,
 tenant_id uuid NOT NULL,
 store_id uuid NOT NULL REFERENCES stores(id) ON DELETE CASCADE,
 order_id uuid NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
 config_id uuid NOT NULL,
 request_hash text NOT NULL,
 state text NOT NULL,
 tracking_number text NOT NULL DEFAULT '',
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE (store_id, order_id)
);
UPDATE supported_countries SET shipping_carriers = array_append(shipping_carriers, 'shippit') WHERE country_code = 'AU' AND NOT ('shippit' = ANY(shipping_carriers));
RESET lock_timeout;
