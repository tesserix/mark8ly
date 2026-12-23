SET lock_timeout = '5s';

-- Why a campaign is paused, when the platform paused it (complaint/bounce
-- guard). NULL for a merchant's own pause.
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS paused_reason TEXT;

-- The send worker reads a store's last 30 days of campaign sends before
-- every batch; store_id has no index of its own.
CREATE INDEX IF NOT EXISTS idx_email_sends_store_kind_created_at
    ON email_sends (store_id, kind, created_at)
    WHERE store_id IS NOT NULL;
