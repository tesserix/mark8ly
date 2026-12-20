-- Removing a promo keeps its redemption row: the row is the once-per-store and
-- once-per-email ledger, so deleting it let a merchant re-apply the code.
SET lock_timeout = '5s';
ALTER TABLE promo_redemptions ADD COLUMN cancelled_at TIMESTAMPTZ;
RESET lock_timeout;
