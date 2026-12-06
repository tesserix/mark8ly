-- Point stored media URLs at a stage's CDN. Idempotent: a second run changes 0 rows.
-- Only our two old prefixes are rewritten; any other URL (a merchant's external link) is left alone.
-- psql -v to=https://cdn.dev.mark8ly.com -f rewrite-media-urls.sql
\set ON_ERROR_STOP on
\set cdn 'https://cdn.mark8ly.com'
\set gcs 'https://storage.googleapis.com/tesseracthub-480811-mark8ly-media'
BEGIN;
CREATE TEMP TABLE rewrite_counts (col text, n bigint) ON COMMIT DROP;

WITH u AS (UPDATE product_media SET url = replace(replace(url, :'cdn', :'to'), :'gcs', :'to')
           WHERE url LIKE :'cdn' || '/%' OR url LIKE :'gcs' || '/%' RETURNING 1)
INSERT INTO rewrite_counts SELECT 'product_media.url', count(*) FROM u;
WITH u AS (UPDATE order_items SET image_url = replace(replace(image_url, :'cdn', :'to'), :'gcs', :'to')
           WHERE image_url LIKE :'cdn' || '/%' OR image_url LIKE :'gcs' || '/%' RETURNING 1)
INSERT INTO rewrite_counts SELECT 'order_items.image_url', count(*) FROM u;
WITH u AS (UPDATE user_profiles SET avatar_url = replace(replace(avatar_url, :'cdn', :'to'), :'gcs', :'to')
           WHERE avatar_url LIKE :'cdn' || '/%' OR avatar_url LIKE :'gcs' || '/%' RETURNING 1)
INSERT INTO rewrite_counts SELECT 'user_profiles.avatar_url', count(*) FROM u;
WITH u AS (UPDATE store_branding SET
             logo_url          = replace(replace(logo_url, :'cdn', :'to'), :'gcs', :'to'),
             favicon_url       = replace(replace(favicon_url, :'cdn', :'to'), :'gcs', :'to'),
             hero_image_url    = replace(replace(hero_image_url, :'cdn', :'to'), :'gcs', :'to'),
             seo_og_image_url  = replace(replace(seo_og_image_url, :'cdn', :'to'), :'gcs', :'to'),
             homepage_content  = replace(replace(homepage_content::text, :'cdn' || '/', :'to' || '/'), :'gcs' || '/', :'to' || '/')::jsonb
           WHERE concat_ws(' ', logo_url, favicon_url, hero_image_url, seo_og_image_url, homepage_content::text)
                   LIKE '%' || :'cdn' || '/%'
              OR concat_ws(' ', logo_url, favicon_url, hero_image_url, seo_og_image_url, homepage_content::text)
                   LIKE '%' || :'gcs' || '/%' RETURNING 1)
INSERT INTO rewrite_counts SELECT 'store_branding (5 columns)', count(*) FROM u;

SELECT col, n AS rows_changed FROM rewrite_counts;
COMMIT;
