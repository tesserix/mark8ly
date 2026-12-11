-- Merchant device push on AWS: a notification write queues a row here and the
-- Backend task's worker delivers it through the Expo push API, replacing the
-- GCP Pub/Sub topic and push subscription. Content is the notification's own
-- title/body (already shown in-app); rows are pruned a week after delivery.
SET lock_timeout = '5s';

CREATE TABLE IF NOT EXISTS merchant_push_outbox (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    store_id    uuid        NOT NULL,
    type        text        NOT NULL,
    title       text        NOT NULL,
    body        text        NOT NULL,
    deep_link   text        NOT NULL DEFAULT '',
    attempts    int         NOT NULL DEFAULT 0,
    claimed_at  timestamptz,
    sent_at     timestamptz,
    last_error  text        NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS merchant_push_outbox_pending_idx
    ON merchant_push_outbox (created_at) WHERE sent_at IS NULL;
