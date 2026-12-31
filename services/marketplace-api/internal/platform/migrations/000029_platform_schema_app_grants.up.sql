-- 000029 — give the app role DML on platform tables created after the AWS cutover.
--
-- Tables copied in at the cutover got explicit grants, but default privileges did
-- not cover this schema, so ownership_transfers (000028), the first table created
-- here since, was unreadable by the app ("permission denied"). Role names differ
-- per stage, so copy them from whoever can already read tenants, and set this
-- schema's default privileges so the next new table is covered too.
DO $$
DECLARE r text;
BEGIN
    FOR r IN
        SELECT DISTINCT grantee FROM information_schema.role_table_grants
        WHERE table_schema = current_schema() AND table_name = 'tenants'
          AND privilege_type = 'SELECT' AND grantee NOT IN ('PUBLIC', current_user)
    LOOP
        EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON ownership_transfers TO %I', r);
        EXECUTE format('ALTER DEFAULT PRIVILEGES IN SCHEMA %I GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO %I', current_schema(), r);
        EXECUTE format('ALTER DEFAULT PRIVILEGES IN SCHEMA %I GRANT SELECT, UPDATE, USAGE ON SEQUENCES TO %I', current_schema(), r);
    END LOOP;
END $$;
