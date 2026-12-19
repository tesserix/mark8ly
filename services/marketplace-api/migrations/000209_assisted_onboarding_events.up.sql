BEGIN;
SET LOCAL lock_timeout = '5s';

-- One submission per request. The request UUID is also the stable event ID.
CREATE TABLE assisted_onboarding_events (
    request_id UUID PRIMARY KEY REFERENCES assisted_onboarding_requests(id) ON DELETE CASCADE,
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    event_type TEXT NOT NULL DEFAULT 'assisted_onboarding.requested',
    occurred_at TIMESTAMPTZ NOT NULL,
    data_files INTEGER NOT NULL,
    image_files INTEGER NOT NULL,
    attempts INTEGER NOT NULL DEFAULT 0,
    available_at TIMESTAMPTZ DEFAULT now(),
    delivered_at TIMESTAMPTZ,
    dead_lettered_at TIMESTAMPTZ,
    UNIQUE (tenant_id, store_id, event_type)
);
CREATE INDEX assisted_onboarding_pending ON assisted_onboarding_events (available_at, request_id)
    WHERE available_at IS NOT NULL;

-- Also covers writers from the previous release during a rolling deployment.
CREATE FUNCTION assisted_onboarding_capture() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    data_count INTEGER;
    image_count INTEGER;
BEGIN
    SELECT count(*) FILTER (WHERE relative_path LIKE 'data/%'),
           count(*) FILTER (WHERE relative_path LIKE 'images/%')
    INTO data_count, image_count FROM assisted_onboarding_files
    WHERE request_id = NEW.id AND uploaded_at IS NOT NULL;

    INSERT INTO assisted_onboarding_events(request_id, tenant_id, store_id, occurred_at, data_files, image_files)
    VALUES (NEW.id, NEW.tenant_id, NEW.store_id, NEW.requested_at, data_count, image_count);

    INSERT INTO audit_logs(tenant_id, store_id, actor_type, actor_user_id, action, resource_type, resource_id, metadata, created_at)
    VALUES (NEW.tenant_id, NEW.store_id, 'user',
        CASE WHEN NEW.consent_by ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
             THEN NEW.consent_by::uuid END,
        'assisted_onboarding.requested', 'assisted_onboarding_request', NEW.id::text,
        jsonb_build_object('from', OLD.status, 'to', NEW.status, 'consent_by', NEW.consent_by,
            'consent_at', NEW.consent_at, 'consent_version', NEW.consent_version,
            'template_version', NEW.template_version, 'data_files', data_count, 'image_files', image_count),
        NEW.requested_at);
    RETURN NEW;
END $$;

CREATE TRIGGER assisted_onboarding_submitted AFTER UPDATE OF status ON assisted_onboarding_requests
FOR EACH ROW WHEN (OLD.status = 'draft' AND NEW.status = 'requested')
EXECUTE FUNCTION assisted_onboarding_capture();

-- Recover outstanding notices without inventing retrospective user actions.
INSERT INTO assisted_onboarding_events(request_id,tenant_id,store_id,occurred_at,data_files,image_files)
SELECT r.id,r.tenant_id,r.store_id,r.requested_at,
       count(*) FILTER (WHERE f.relative_path LIKE 'data/%'),
       count(*) FILTER (WHERE f.relative_path LIKE 'images/%')
FROM assisted_onboarding_requests r
LEFT JOIN assisted_onboarding_files f ON f.request_id=r.id AND f.uploaded_at IS NOT NULL
WHERE r.status='requested' AND r.slack_notified_at IS NULL AND r.consent_at IS NOT NULL AND r.requested_at IS NOT NULL
GROUP BY r.id;
COMMIT;
