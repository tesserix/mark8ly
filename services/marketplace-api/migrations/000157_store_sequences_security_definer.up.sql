-- The stores AFTER INSERT trigger creates mk_seq_order_<id> / mk_seq_return_<id>.
-- That is DDL in schema public, which the app role deliberately lacks CREATE on
-- (AWS). Run the function with its owner's (the migrator's) rights instead.
-- Safe: the body formats identifiers with %I and derives names only from NEW.id.
-- search_path is pinned so a caller cannot shadow anything the body resolves.
ALTER FUNCTION mk_create_store_sequences() SECURITY DEFINER SET search_path = public, pg_temp;
REVOKE ALL ON FUNCTION mk_create_store_sequences() FROM PUBLIC;
