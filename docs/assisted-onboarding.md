# Assisted onboarding

A store owner can hand the Mark8ly pre-sales and support team their catalogue data and images so the team sets the store up for them. Payments and shipping are never shared; the owner configures those.

## Flow

1. Owner opens **Settings → Assisted setup** (admin role). The page shows the retention schedule first.
2. Owner downloads the six CSV templates and the read-me from `apps/admin/public/templates/assisted-onboarding/`, fills them in, and uploads them with an `images/` folder (`products/<handle>/1.jpg`, `categories/<handle>.jpg`, `brand/`, `storefront/`).
3. Owner ticks the consent statement and sends the request. It is **once per store**: the row is unique on `store_id` and `Submit` is a conditional `draft → requested` update. Afterwards the page points to Support.
4. Slack gets a notice (no owner name or email). The console queue is the source of truth; a failed Slack post leaves `slack_notified_at` null and the console shows "Not sent".
5. Staff open **Mark8ly → Onboarding assistance** in the console, download files through short-lived signed links (each download is audited), and mark the request complete.
6. **Completing the request ends staff access automatically.** Download links are refused from then on.

## Retention (automated, no extra cost)

| When | State |
|---|---|
| Request open | Staff can download files |
| Completion → +30 days | Files kept, staff access already ended |
| +30 → +60 days | Archived: hidden from owner and staff |
| After +60 days | Objects deleted, file rows removed |
| Draft untouched 30 days | Objects and draft deleted |

Enforced by `assistedonboarding.Service.RunRetention`, run every 6 hours by an in-process worker (admin/both mode, `RUN_WORKERS`). No lifecycle rules, queues or extra services are needed. Tenant purge also removes the request rows.

## Storage and security

- Private bucket only (`MARKETPLACE_MEDIA_STORE=s3` → `PRIVATE_S3_BUCKET`, or the private GCS bucket). No bucket means the feature is disabled.
- Keys: `assisted-onboarding/<tenant_id>/<request_id>/<relative path>`. Paths are validated server side (`data/*.csv|xlsx`, `images/<section>/…`, no SVG, no traversal), sizes are verified after upload and oversize objects are deleted.
- The admin BFF only proxies five allow-listed calls (`lib/assistedOnboarding.ts`).
- Consent (who, when, text version) is stored on the request.

## Deployment checklist (not done by the code)

- `onboarding-requests` is federated in tesserix-home `infra/aws/sst.config.ts` (`FEDERATION_MARK8LY_MARKETPLACE_API_ENDPOINTS`).
- Slack notice: uses `ASSISTED_ONBOARDING_SLACK_WEBHOOK_URL` if set, otherwise the support-channel `SLACK_WEBHOOK_URL` that production already provides (none in development, so no notice there).
- Browser `PUT` is already allowed on the private bucket for the admin origins (`uploadCors` in `infra/aws/sst.config.ts`).
- Tenant purge deletes the stored files through the blob reaper (private bucket, `assisted-onboarding/` prefix).
- Schema: migration `000208_assisted_onboarding` lives in `services/marketplace-api/migrations` like the rest of this service's schema.
