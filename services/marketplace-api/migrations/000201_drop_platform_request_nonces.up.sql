-- 000201 — drop the platform admin replay-nonce table (000101).
--
-- It backed the HMAC scheme on /api/v1/platform. That surface now
-- authenticates only by IAM (packages/platformauth), where SigV4 bounds
-- replay, so nothing reads or writes this table any more.
DROP INDEX IF EXISTS idx_platform_request_nonces_expires_at;
DROP TABLE IF EXISTS platform_request_nonces;
