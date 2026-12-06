-- Tenant purge drops each store's mk_seq_order_<id> / mk_seq_return_<id>.
-- Since 157 those sequences are owned by the migrator, and only an owner may
-- DROP, so the app role's purge failed. Drop them with the owner's rights.
-- Safe: names come only from a uuid argument, formatted with %I.
CREATE OR REPLACE FUNCTION mk_drop_store_sequences(p_store_id uuid)
RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public, pg_temp
AS $$
DECLARE
    suffix text := translate(p_store_id::text, '-', '_');
BEGIN
    EXECUTE format('DROP SEQUENCE IF EXISTS %I', 'mk_seq_order_' || suffix);
    EXECUTE format('DROP SEQUENCE IF EXISTS %I', 'mk_seq_return_' || suffix);
END;
$$;
