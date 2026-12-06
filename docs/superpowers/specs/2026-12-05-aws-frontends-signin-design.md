# mark8ly on AWS: frontends, media and sign-in

Status: awaiting owner approval, 2026-12-05. Branch `aws`. Builds on `infra/aws/` (SST app, development
stage already serving both APIs against a full copy of prod data).

## Why

mark8ly is leaving the shared GKE estate for AWS (ap-south-1), on its own, at a cost one person can
carry. The backend and database already run in the AWS development account. What's missing is
everything a person sees: the onboarding (signup/marketing) site, the storefront, the merchant
admin, media, and sign-in.

Sign-in today depends on two pieces of the shared estate that are not coming along: self-hosted
Zitadel (`auth.tesserix.app`) and `auth-bff`, which was built as a reusable central login service.
With mark8ly isolated, neither earns its keep. The owner chose to **design sign-in cleanly on Cognito
rather than carry Zitadel users across**. There is one active seller (Sugarcoat); they have agreed to
set a new password provided all of Sugarcoat's data comes across. No storefront shopper has an
account yet.

## Goals

1. Onboarding and storefront running in development on real (prod-copy) data, so the backend and
   database integrations are proven through the real UI.
2. Product media on S3 instead of GCS.
3. Seller and shopper sign-in on Cognito, with the same user experience as today: sign up with
   email, verify the email, set a password; sign in with email and password; reset password by email.
4. `auth-bff` retired. Its mark8ly-specific duties move into marketplace-api as an `auth` module.
5. OpenFGA retired. Tenant and store roles live in Postgres tables in the marketplace database.
6. The merchant admin running in development on Cognito sign-in; Sugarcoat's owner signs in with the
   same email and finds their stores, products, orders and team as before.

## Non-goals

- Migrating Zitadel users, passwords, TOTP secrets or sessions. Everyone sets a new password.
- Production cutover. This document gets development to "everything works"; the cutover is planned
  separately and rehearsed on development.
- Merchant custom domains on AWS (today: cert-manager + Istio created by marketplace-api's k8s
  client). Development serves only `*.dev.mark8ly.com`. Custom-domain verification in development
  must fail cleanly, not crash.
- The otto support chat (being shut down; hide its UI where it is still reachable).
- The live setup-progress stream (SSE). Replace it with polling the same data.
- Outgoing email to real customers from development (see constraints).
- The super-admin/ops console inside admin (separate later project). Admin's support-ticket pages
  (`app/(admin)/support/platform/*`) call tesserix-home's platform API with a Zitadel machine token;
  on AWS they are hidden behind config until that project brings tickets into mark8ly (my call).
- The mobile apps (owner's decision: after the GCP -> AWS migration). Mobile admin signs in through
  auth-bff/Zitadel (`internal/authbffclient/mobile_*`, `internal/auth/zitadel_verifier.go`); on AWS
  those routes return a clear "not available" error rather than crash, and the Zitadel bearer
  verifier stays only while GKE prod needs it. Consequence: the mobile admin app stops signing in
  when prod cuts over, until it is reworked for Cognito.
- Tenant SSO (`internal/platform/ssousers`, Zitadel-brokered enterprise IdPs). Disable it for now;
  record which tenants, if any, have it configured in prod data.

## Anti-goals (would be a failure even if it works)

- Development touching anything production: prod DNS records other than the one NS delegation, prod
  Zitadel, prod GCS writes, prod cookies, emails to real customers.
- Sign-in pages that look like AWS's hosted UI instead of mark8ly's own pages.
- A wildcard `ssm:GetParameter` over `/mark8ly/*`, or app credentials anywhere but SSM SecureString
  (see `/AGENTS.md`).
- A new always-on service. Everything new runs on Lambda or CloudFront.

## Decided

### Domains (development)

| What | Host |
|---|---|
| onboarding / marketing | `dev.mark8ly.com` |
| storefront | `{slug}.dev.mark8ly.com` |
| admin login | `admin.dev.mark8ly.com` |
| store admin | `{slug}-admin.dev.mark8ly.com` |
| APIs | `api.dev.mark8ly.com` |
| media | `cdn.dev.mark8ly.com` |

- `dev.mark8ly.com` is a Route 53 hosted zone in the development account, delegated by four NS
  records the owner adds in Cloudflare. SST manages records and ACM certificates in that zone; no
  Cloudflare token exists in AWS.
- One wildcard certificate `*.dev.mark8ly.com` (plus the apex) in us-east-1 for CloudFront.
- The host-classification code (admin `lib/auth/host-policy.ts`, `middleware.ts`
  `deriveCanonicalLoginOrigin`, `lib/auth/cross-domain-handoff.ts`; storefront `lib/host-policy.ts`,
  `lib/slug.ts`; marketplace-api `internal/domainvalidate`) treats `dev.mark8ly.com` as its own
  base domain alongside `mark8ly.com`, so `dev.mark8ly.com` is the apex (not a store called "dev")
  and `{slug}-admin.dev.mark8ly.com` sends sign-in to `admin.dev.mark8ly.com`. The existing unit
  tests for these files get development cases.
- Cookies: development uses its own cookie names and keys, scoped to `.dev.mark8ly.com`, so a prod
  cookie (scoped to `.mark8ly.com`, and therefore sent to development hosts too) is ignored.

### Frontends

- admin, onboarding and storefront (Next.js 16.4.5, `output: "standalone"`) deploy with SST's
  `Nextjs` component, OpenNext pinned to a version whose peer range includes 16.4.5 (3.10.4 or
  later). One CloudFront distribution per app; the storefront distribution answers
  `*.dev.mark8ly.com` except the hosts that belong to other apps.
- **Server-to-API calls (builder check; my call).** The apps' servers call `/internal/*` on every
  request (store lookup in storefront middleware, tenants/stores in admin), which on GKE stays
  inside the cluster. On AWS the Next.js server functions call the admin and storefront function
  URLs **directly, signed with SigV4** using their own IAM role (`lambda:InvokeFunctionUrl` on just
  those two functions). The function URLs stay IAM-only and `/internal` is never on a public edge.
  The change is one place per app: the shared fetch helper signs when an env flag is set; GKE is
  unchanged.
- `api.dev.mark8ly.com` exists only for what the browser calls directly (e.g. admin's media upload
  client reads `NEXT_PUBLIC_MARKETPLACE_API_URL`): CloudFront in front of the APIs with `/internal/*`
  returning 404, matching GKE's Istio rule. If nothing in the onboarding/storefront browser code
  needs it, it waits for Phase 2.
- Country detection: code reads `CF-IPCountry`. Add `CloudFront-Viewer-Country` as a fallback (keep
  the Cloudflare header for prod-on-GKE until cutover).
- `x-forwarded-host` / `x-forwarded-proto` are trusted for callbacks and redirects. CloudFront must
  pass the viewer host to the origin (OpenNext's default setup does this; verify).
- Storefront `/media/[kind]/[id]/[version]` uses `sharp`; it must be built for Lambda arm64 or x86
  to match the function.
- Secrets the apps need come from SSM as today's services do: per-name read grants. Next.js server
  code on Lambda reads them at cold start (builder's call how: the Parameters and Secrets extension
  like the Go APIs, or SST-linked SecureString values; not plain-text Lambda env vars).

### Media on S3

- Two buckets per stage: public (product images, branding) and private (personalisation
  artwork), mirroring `MARKETPLACE_GCS_BUCKET` / `MARKETPLACE_PRIVATE_GCS_BUCKET`.
- Public media is served through CloudFront at `cdn.dev.mark8ly.com` with origin access control; the
  bucket itself is not public.
- marketplace-api gets an S3 implementation of its media storage (presigned PUT, 15-minute TTL as
  today) selected by config; GCS stays the default for GKE until cutover.
- Copy existing objects GCS -> S3 for development and rewrite stored media URLs in the database.
  Script it so cutover repeats it exactly. Until that runs, images still load from GCS.
- `next/image` remote patterns gain the development CDN host.

### Sign-in

- **Cognito**, two user pools per stage: **sellers** and **shoppers**. The same email in both is
  two separate identities, as today (admin project vs storefront project in Zitadel).
- **Flows, unchanged from the user's point of view:**
  - sign up: email + password, verify the email by code, then signed in;
  - sign in: email + password;
  - forgot password: code by email, set a new password;
  - sellers: optional TOTP MFA (today's `usermfa`), and the new-device email code (today's
    `deviceguard` + `loginotp`).
  Google/Apple sign-in: not in this phase.
- **mark8ly's own pages** collect credentials and call Cognito's user-pool API from the server side
  (no hosted UI). Cognito sends verification and reset emails until a real email provider is
  configured (see constraints).
- **No auth-bff.** marketplace-api gains `internal/auth`, which:
  - verifies the Cognito result and mints mark8ly's session cookie (encrypted, small: user id,
    current tenant, current store, expiry), as `auth-bff/internal/session` does now;
  - exposes what admin and storefront call today on auth-bff (`/auth/session`, logout,
    switch-tenant, switch-store, the cross-domain admin handoff, active sessions list/revoke), at
    paths the frontends are updated to use;
  - keeps the existing session registry, device guard, email step-up and MFA behaviour, ported from
    auth-bff and backed by marketplace database tables.
  - Shopper sessions stay as today: the storefront mints its own per-store HMAC cookie
    (`mp_customer_session`) once Cognito has verified the shopper.
- **Existing users (owner's decision: no general migration).** Apart from Sugarcoat there are no
  active users, so there is no export and no automatic linking. Business tables keep today's user
  ids; a mapping (Cognito `sub` -> mark8ly user id) is the only new link. A small operator command
  (`cmd/link-user`, run as a one-off task) creates a Cognito user for a given existing mark8ly user
  id and email and records the mapping; Cognito then emails them to set a password. It is run for
  Sugarcoat's owner and team and for the owner's own demo stores. Anyone else signs up fresh.
- **Signup and invitations** (onboarding `ProvisionStaff`, invitations, password reset, account
  deletion in `internal/platform/...`) call Cognito's admin API instead of Zitadel's. The
  `zitadeladmin` client is removed once nothing uses it.

### Roles (OpenFGA -> Postgres)

- Tables `tenant_members(tenant_id, user_id, role)` and `store_members(store_id, user_id, role)`
  in the marketplace database, seeded from the 19 tuples in OpenFGA's prod data.
- Today's model, kept exactly: tenant roles owner ⊇ admin ⊇ staff ⊇ viewer, plus cashier; store
  roles owner/manager/staff/viewer, with tenant roles inherited by the tenant's stores. Source of
  truth for the model: `infra/openfga/model.fga`.
- The rules live in Go behind the existing `authz.Client` interface, so callers don't change. The
  `fga.write_membership` outbox kind writes rows instead of tuples.
- The OpenFGA container leaves the Backend task.

## Order

**Phase 1 (no sign-in work):** domain + certificates, host-classification change, onboarding and
storefront on AWS, APIs behind `api.dev.mark8ly.com`, S3 media and the copy, polling instead of SSE
where onboarding/storefront need it. **Done when:** the owner browses Sugarcoat on
`sugarcoat.dev.mark8ly.com`, product images load from `cdn.dev.mark8ly.com`, cart and guest
checkout reach the payment step, and `dev.mark8ly.com` renders the signup pages.

**Phase 2:** roles in Postgres, `internal/auth` + Cognito, signup/invite/reset on Cognito, admin on
AWS, auth-bff and OpenFGA removed from the AWS stack. **Done when:** a fresh store can be signed up
on `dev.mark8ly.com` end to end, and Sugarcoat's owner sets a password and sees all of Sugarcoat's
data in `sugarcoat-admin.dev.mark8ly.com`.

## Constraints

- Secrets: SSM SecureString under `/mark8ly/<stage>/`, per-name read grants, values never on a
  command line or in logs (`/AGENTS.md`).
- **No email to real customers from development.** Development holds a prod copy. **My call (builder
  check):** development sends all mail (mark8ly's own codes, invitations, notifications, and
  Cognito's verification/reset mail) through **Amazon SES left in sandbox mode**. SES in sandbox
  delivers only to addresses verified in the account, which makes it a hard allow-list enforced by
  AWS rather than by our code: the owner's addresses, Sugarcoat's owner (with their agreement) and
  the fresh-signup test address. Everything else bounces. Production later asks AWS to lift the
  sandbox. marketplace-api's notification sender gets an SES implementation selected by config.
- Prod on GKE keeps working unchanged throughout: every code change is behind config, and the `aws`
  branch must still build and pass tests for the GKE deployment until cutover.
- Deploys: show `sst diff` first; the owner approves before `sst deploy`.
- Cost: no new always-on compute; Route 53 zone (~US$0.50/month) is the only fixed addition.

## Left to the builder

- Exact CloudFront layout for `api.dev.mark8ly.com` (host vs path routing) and how the Next.js
  Lambdas read SSM values.
- Cognito pool settings beyond the flows above (password policy at least as strict as today's
  Zitadel policy; token lifetimes; account recovery by email only).
- Table names/shape for the user mapping and the ported auth-bff tables.
- How polling replaces the setup-progress stream.
- Splitting the work into PRs.
