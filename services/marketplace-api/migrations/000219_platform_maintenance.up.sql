SET lock_timeout = '5s';

-- Maintenance mode (#1576). One row: the last good answer from Tesserix
-- platform-api's GET /v1/maintenance, written by the backend task's poller and
-- read by every API process. checked_at is when that answer was fetched; a
-- reader treats a row older than 90 seconds as stale and fails open.
CREATE TABLE IF NOT EXISTS platform_maintenance (
    id         SMALLINT    PRIMARY KEY CHECK (id = 1),
    active     BOOLEAN     NOT NULL DEFAULT false,
    surfaces   TEXT[]      NOT NULL DEFAULT '{}',
    message    TEXT,
    ends_at    TIMESTAMPTZ,
    updated_at TIMESTAMPTZ,
    checked_at TIMESTAMPTZ NOT NULL
);
