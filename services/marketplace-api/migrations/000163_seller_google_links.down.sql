-- Removing this policy could re-enable passwords reset directly in Cognito.
-- Roll forward after any Google-only conversions; do not roll back live links.
DO $$ BEGIN
    IF EXISTS (SELECT 1 FROM seller_google_links) THEN
        RAISE EXCEPTION 'cannot remove Google-only policy while linked accounts exist';
    END IF;
END $$;
DROP TABLE seller_google_links;
