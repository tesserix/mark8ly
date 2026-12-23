SET lock_timeout = '5s';
-- Web "Notify me when it's back" (F59). A signup is now for one variant, may
-- come from a guest (email only), and is sent once: notified_at marks it done.
ALTER TABLE product_notify_subscriptions
    ADD COLUMN store_id    UUID,
    ADD COLUMN variant_id  UUID,
    ADD COLUMN email       VARCHAR(320),
    ADD COLUMN notified_at TIMESTAMPTZ,
    ALTER COLUMN customer_id DROP NOT NULL;

-- Existing (mobile, signed-in) rows take the address and store of their profile.
UPDATE product_notify_subscriptions s
   SET email = cp.email, store_id = cp.store_id
  FROM customer_profiles cp
 WHERE cp.id = s.customer_id;

-- A row whose profile is gone has no address to send to, so it can never be
-- delivered; the profile's erasure or the store's purge should already have
-- removed it.
DELETE FROM product_notify_subscriptions WHERE email IS NULL OR store_id IS NULL;

ALTER TABLE product_notify_subscriptions
    ALTER COLUMN email SET NOT NULL,
    ALTER COLUMN store_id SET NOT NULL,
    DROP CONSTRAINT IF EXISTS product_notify_subscriptions_customer_id_product_id_notify__key;

-- One pending signup per address and variant; a sent one no longer blocks a new one.
CREATE UNIQUE INDEX product_notify_subs_pending_uniq
    ON product_notify_subscriptions (store_id, product_id,
        COALESCE(variant_id, '00000000-0000-0000-0000-000000000000'::uuid),
        lower(email), notify_type)
    WHERE notified_at IS NULL;

CREATE INDEX product_notify_subs_pending_back_in_stock
    ON product_notify_subscriptions (store_id)
    WHERE notified_at IS NULL AND notify_type = 'back_in_stock';

-- Erasure finds guest rows by address.
CREATE INDEX product_notify_subs_store_email
    ON product_notify_subscriptions (store_id, lower(email));
