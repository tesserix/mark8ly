DROP INDEX IF EXISTS idx_email_sends_store_kind_created_at;
ALTER TABLE campaigns DROP COLUMN IF EXISTS paused_reason;
