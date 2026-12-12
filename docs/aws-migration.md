# mark8ly: GKE → AWS migration runbook

Follows the playbook in `tesserix/aws-foundation/docs/migration`. Stack details and commands
are in `infra/aws/README.md`.

## Phase status

| Phase | State |
|---|---|
| 0 Inventory | done (Dec 2026, in the AWS design spec and `infra/aws/README.md`) |
| 1 Foundation | done: accounts, deploy roles, `dev.mark8ly.com` zone |
| 2 Development stack | done 2026-12-05 (prod copy restored) |
| 3 UI and API | done |
| 4 Sign-in | done 2026-12-07: Cognito, Google, roles checked |
| 5 Email, payments, webhooks | email done 2026-12-08 (Resend); payments reachable, signed test payment pending |
| 6 Background work, alerts | workers running; alarms in #1210, waiting on the Slack webhook |
| 7 Mobile | **deferred until after GKE removal** (no real mobile users: 5 devices, all team/App Review, checked 2026-12-08) |
| 8 Prod stack | in progress (this section) |
| — Console | core console sections move into admin before cutover (design next) |
| 9 Rehearsal | not started |
| 10 Cutover | not started |
| 11 GKE removal | not started |

Cutover order agreed 2026-12-08: prod stack → console in admin → rehearsal → cutover → soak →
remove mark8ly from GKE → mobile sign-in on Cognito.

## Phase 8: prod stack

### Decisions needed

1. **DNS for `mark8ly.com`: (a) Cloudflare, decided 2026-12-08, built in #1212.** Development uses a Route 53 zone delegated from Cloudflare.
   Prod can't delegate the apex that way. Options:
   - **(a) Keep Cloudflare as the DNS for `mark8ly.com`** and switch the SST config to
     `sst.cloudflare.dns` for production (needs a Cloudflare API token with DNS edit on the zone,
     in SSM/CI). Records stay "DNS only" for CloudFront hosts. Least change; recommended.
   - (b) Move the whole zone to Route 53. Loses Cloudflare's proxy and caching for the marketing
     site and changes how tenant custom domains are pointed.
2. **Address autocomplete (Geoapify)**: wired in #1212 (`geoapify/api-key`, source
   `kv/mark8ly/app/mark8ly-geoapify-api-key`). Was not wired on AWS: `GEOAPIFY_API_KEY` is read by the
   storefront and admin Next.js servers but not set. Add it (copy from OpenBao) on both stages.
3. **Sentry**: nothing to wire (mobile-only; the API reads `SENTRY_DSN` but never uses it).
   **Break-glass login: dropped** on AWS (decided 2026-12-08); its OpenBao entries retire with GKE.
4. Dropped on purpose (no AWS consumer): Zitadel credentials (the Tesserix platform-token and
   console catalog clients included), GIP keys, OAuth client of the old flow, platform-admin
   secrets, MCP key. Platform tickets, the announcements banner and the plan and promo catalogs
   come from Tesserix platform-api over IAM instead: production's pinned roles sign their calls,
   no secret involved (`TESSERIX_PLATFORM_API` in `infra/aws/sst.config.ts`).
   The reverse direction (console operators managing tenants over IAM): production's
   MarketplaceAdmin function admits Tesserix platform-api's role (`TESSERIX_FEDERATION`) through two
   resource-policy statements (`TesserixPlatformApiUrl`, `TesserixPlatformApiInvoke`) and the
   `PLATFORM_*` env vars, set on that function only. The function keeps SST's generated
   name (`mark8ly-<stage>-MarketplaceAdminFunction-<hash>`); renaming it would replace the function
   and its URL. The `marketplaceAdminUrl` stack output is the URL Tesserix's console is configured
   with, and Tesserix references the production function's generated ARN. The sites' own invoke grant only allows
   `lambda:InvokeFunction` via the function URL.

### Parameters in the prod account (`/mark8ly/production/…`, SecureString, console or stdin)

Copy unchanged from OpenBao (`openbao-mark8ly-production`, property `value`); do not rotate.

| SSM name | Source | Note |
|---|---|---|
| `marketplace-api/encryption-key` | `mark8ly/app/mark8ly-marketplace-api-encryption-key` | **Must be prod's**: encrypted columns |
| `storefront-key` | `mark8ly/app/mark8ly-marketplace-api-storefront-key` | |
| `internal-auth-secret` | `mark8ly/app/mark8ly-marketplace-api-internal-auth` | |
| `platform-internal-auth-secret` | `mark8ly/app/mark8ly-platform-api-internal-auth` | |
| `audit-ingest-secret` | `mark8ly/app/mark8ly-audit-ingest-secret` | |
| `auth/session-encrypt-key` | `mark8ly/app/mark8ly-session-encrypt-key` | Exactly 32 characters; check length after copying |
| `auth/email-otp-pepper` | `mark8ly/app/mark8ly-email-otp-pepper` | |
| `marketplace-api/customer-session-secret` | storefront session secret on GKE (confirm path) | |
| `stripe/billing-secret-key` | `mark8ly/app/mark8ly-stripe-billing-secret-key-live` | Live key |
| `stripe/billing-webhook-secret` | `mark8ly/app/mark8ly-stripe-billing-webhook-secret-live` | Same Stripe endpoint URL, so same secret |
| `resend/api-key` | `homechef/homechef-api/fe3dr-resend-api-key` | Shared with homechef |
| `resend/webhook-secret` | `mark8ly/app/mark8ly-resend-webhook-secret` | Existing prod webhook; its URL changes to `admin.mark8ly.com/webhooks/resend` at cutover |

New values:

| SSM name | Value |
|---|---|
| `marketplace-api/database-url` | `marketplace_app` role on the prod RDS (after first deploy) |
| `google/client-id`, `google/client-secret` | New OAuth client in Google project `mark8ly-prod`, redirect `https://admin.mark8ly.com/auth/google/callback` (+ storefront callback); `googleSignin` is on for every stage; create both parameters before the prod deploy or the API stops |
| `slack/alerts-webhook` | Slack incoming webhook for prod alarms (`#mark8ly-alerts`) |
| `slack/notices-webhook` | Slack incoming webhook for signup and account notices (`#mark8ly-supports`; same value as GKE's `mark8ly-supports-slack-webhook`) |
| `openfga/datastore-uri` | Not needed: prod deploys straight at `rollout = 3` |

### Account and CI

- [ ] GitHub environment `production` on `tesserix/mark8ly`: required reviewer; secrets none
      (no `DEV_RECIPIENTS` on prod: the allowlist is development-only).
- [ ] `deploy-aws.yml` gains a manual `production` job (workflow_dispatch only).
- [ ] SES production access: requested 2026-12-08, pending. Resend sends regardless.
- [ ] aws-foundation `shared/prod` applied (prod-postgres, WAF ACLs); `scripts/bootstrap-db.sh production` run.
- [ ] First deploy on an empty database; migrations; alarms live; Slack test alert received.
