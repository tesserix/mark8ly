-- 000201 down — recreate platform_request_nonces exactly as 000101 did.
CREATE TABLE IF NOT EXISTS platform_request_nonces (
    nonce      UUID PRIMARY KEY,
    seen_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_platform_request_nonces_expires_at
    ON platform_request_nonces (expires_at);
