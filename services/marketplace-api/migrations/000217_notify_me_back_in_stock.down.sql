SET lock_timeout = '5s';
-- Guest rows cannot survive a NOT NULL customer_id, and a customer may now hold
-- several rows per (product, type); keep the newest so the old UNIQUE fits.
DELETE FROM product_notify_subscriptions WHERE customer_id IS NULL;
DELETE FROM product_notify_subscriptions s
 USING product_notify_subscriptions newer
 WHERE newer.customer_id = s.customer_id
   AND newer.product_id = s.product_id
   AND newer.notify_type = s.notify_type
   AND (newer.created_at, newer.id) > (s.created_at, s.id);

DROP INDEX IF EXISTS product_notify_subs_store_email;
DROP INDEX IF EXISTS product_notify_subs_pending_back_in_stock;
DROP INDEX IF EXISTS product_notify_subs_pending_uniq;

ALTER TABLE product_notify_subscriptions
    DROP COLUMN notified_at,
    DROP COLUMN email,
    DROP COLUMN variant_id,
    DROP COLUMN store_id,
    ALTER COLUMN customer_id SET NOT NULL,
    ADD CONSTRAINT product_notify_subscriptions_customer_id_product_id_notify__key
        UNIQUE (customer_id, product_id, notify_type);
