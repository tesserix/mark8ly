SET lock_timeout = '5s';
ALTER TABLE promo_redemptions DROP COLUMN IF EXISTS cancelled_at;
RESET lock_timeout;
