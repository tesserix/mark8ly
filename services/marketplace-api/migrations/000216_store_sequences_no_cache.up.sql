SET lock_timeout = '5s';
-- Order (and so invoice) and return numbers jumped by 50: each sequence had
-- CACHE 50, which reserves 50 values per database connection, and the API's
-- short-lived connections discard most of them (orders 00001, 00051, 00101…).
-- Invoice numbers need to be consecutive (India GST rule 46), so reserve one
-- value at a time. The function keeps the owner's rights from 000157.
CREATE OR REPLACE FUNCTION mk_create_store_sequences()
RETURNS trigger
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public, pg_temp
AS $$
DECLARE
    order_seq  text;
    return_seq text;
BEGIN
    order_seq  := format('mk_seq_order_%s',  translate(NEW.id::text, '-', '_'));
    return_seq := format('mk_seq_return_%s', translate(NEW.id::text, '-', '_'));
    EXECUTE format('CREATE SEQUENCE IF NOT EXISTS %I START WITH 1 INCREMENT BY 1 CACHE 1 MINVALUE 1', order_seq);
    EXECUTE format('CREATE SEQUENCE IF NOT EXISTS %I START WITH 1 INCREMENT BY 1 CACHE 1 MINVALUE 1', return_seq);
    RETURN NEW;
END;
$$;
REVOKE ALL ON FUNCTION mk_create_store_sequences() FROM PUBLIC;

DO $$
DECLARE
    s record;
BEGIN
    FOR s IN SELECT sequencename FROM pg_sequences
             WHERE schemaname = 'public' AND sequencename LIKE 'mk\_seq\_%'
    LOOP
        EXECUTE format('ALTER SEQUENCE %I CACHE 1', s.sequencename);
    END LOOP;
END $$;
