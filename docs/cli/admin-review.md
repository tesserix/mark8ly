> Historical GIP/GKE implementation notes. The current release uses AWS/Cognito and a store-bound CLI grant. See [AWS release notes](aws-release.md) and the [current CLI guide](../../cli/README.md).

# Mark8ly admin API review and CLI scope

Reviewed from working-tree source on 2026-12-10. This is a source review and implementation plan; deployed routes, real tenant access, provider credentials and payments have not been exercised. The new browser login has local HTTPS acceptance tests with synthetic identity/API services. Existing untracked checkout work is outside this change.

Start with [the complete declaration index](api-inventory.md) and its [machine-readable counterpart](api-inventory.json). The index scans all four Go services (including startup registrations and marketplace admin/mobile/storefront/public handlers), plus every admin page, Next.js API route, and admin action/client source. It currently records 496 API declarations, 73 admin pages and 69 Next.js API route files. It includes conditional registrations, not just enabled routes. It is not an OpenAPI schema: request bodies, response envelopes, pagination and handler-internal rules remain owned by the linked Go DTOs/handlers and TypeScript clients. Do not generate an unrestricted client from route existence alone.

## Actual architecture

The current system has `platform-api`, `auth-bff`, `marketplace-api` and `otto`; older README/CLAUDE/architecture descriptions of many independent commerce services and Keycloak are stale. Current identity is Firebase/Google Identity Platform (GIP), browser cookies are managed by auth-BFF, authorization is OpenFGA, and marketplace domain handlers are consolidated. There is no current draw.io diagram under `docs/` to validate against.

| Surface | Identity | Tenant/store authority | Intended consumer |
|---|---|---|---|
| Admin Next.js pages, API routes and server actions | `m8_session` validated by auth-BFF | middleware resolves hostname and switches only after membership checks | human browser |
| `/api/v1/admin/...` on marketplace | `HeaderTrustAuth`, identity headers plus deployment internal secret | store projection ownership, per-route FGA, subscription gates | trusted admin server; never send its internal secret to a CLI |
| `/api/v1/mobile/admin/...` | GIP bearer signature verification | first usable tenant custom claim, FGA, store ownership | existing mobile client; initial CLI reads |
| `/api/v1/cli/context` (added here) | GIP bearer, tenant required, rate limit | live FGA staff check; returns verified user/tenant only | CLI bootstrap; requires server deployment |
| Enterprise API-key subsystem | bcrypt-verified `mk8_live_` / `mk8_test_` key | tenant/store/scopes embedded in key record | public API middleware exists but is not mounted |
| Platform `/internal/...` | server trust boundary and internal authentication configuration | handler-specific FGA using forwarded UID; platform owns membership/store creation | trusted services; future CLI gateway must proxy explicitly |
| Otto | separate tickets and conversation authorization | tenant/user plus conversation membership | support chat; requires separate transport work |

```mermaid
flowchart LR
    Browser[Admin browser] --> BFF[Auth BFF: GIP + MFA + session]
    Browser --> Admin[Next.js admin: host resolution]
    Admin --> Platform[Platform API: tenants / stores / team]
    Admin --> Marketplace[Marketplace admin handlers]
    CLI[Initial CLI: imported GIP token] --> Context[CLI context: verified user / tenant]
    CLI --> Mobile[Existing mobile bearer read routes]
    Context --> FGA[OpenFGA]
    Mobile --> FGA
    Mobile --> Stores[Store ownership projection]
    Marketplace --> FGA
```

A tenant is a workspace, a store is a separate entity with its own ID/slug, and a GIP identity-pool tenant is a third concept. Never substitute any of these IDs for one another. User IDs are strings, not necessarily UUIDs.

## UI task list and CLI coverage plan

All command names below are planned unless marked implemented. Exact registered paths, verbs and role constants are in the declaration index; the store-scoped marketplace root is `/api/v1/admin/stores/:storeId`. Next.js paths sometimes differ from backend paths and many browser forms use server actions rather than route files.

| User task / UI | Owning API and operations | Proposed CLI | Constraints / acceptance |
|---|---|---|---|
| Sign in, MFA, reset password, accept invitation | auth-BFF auto-login, OTP, MFA, platform verification/invitation | `auth login`, `auth status`, `auth logout` | Automatic browser sign-in, MFA/email verification and explicit store approval implemented locally; separately scoped grants and refresh still required. Password reset and invite acceptance remain human flows. |
| Choose workspace and store; open correct admin | platform memberships/stores, marketplace stores, custom-domain resolver | `stores list`, `stores use`, `auth status` | Implemented store selection within token's server-selected tenant; no implicit first store; cross-tenant switching is not implemented. |
| Create workspace/store, edit store name/region/currency/contact | platform onboarding/session/verification/completion; internal store create/update; general settings actions | `setup plan/apply`, `stores create/update` | Platform owns creation and entitlements; add explicit authenticated gateway, do not call internal APIs from CLI. |
| Setup checklist / dashboard | dashboard + setup-progress GET/SSE/WS; metrics | `setup status`, `analytics ...` | Stream support and role checks needed; initial `api get` only supports JSON reads on existing bearer paths. |
| Catalog: products, variants, status, duplicate, bulk | products CRUD/copy/bulk, variant PATCH | `products list/get/create/update/delete/copy`, `products bulk` | Staff read, admin write, owner product delete. Validate DTOs; report each bulk result. |
| Categories / taxonomy | categories GET/POST/PATCH/DELETE | `categories ...` | Parent relationships, duplicates and delete effects require typed validation. |
| Product media, logo, theme and branding | signed upload URL + object upload + media attach/recrop; branding GET/PUT | `media upload`, `branding ...`, `themes ...` | Signed URLs are credentials; restrict upload host, never print them; multi-step recovery. |
| CSV migration | csv-imports submit/list/status/cancel/errors; product CSV export | `products import/export`, `jobs get/wait/cancel/errors` | Multipart/streaming support, bounded polling, partial-row results and safe file paths. |
| CMS pages and SEO | pages CRUD, branding/settings | `pages ...` | Draft/published and HTML sanitization must match server; publishing is an explicit action. |
| Orders, manual order, cancellation, invoice/receipt | orders list/get/create/confirm/fulfill/cancel/refund; document/email endpoints | `orders ...` | Amounts/currency and lifecycle authoritative on server. Refund, cancel and sending documents require operation-specific confirmation. |
| Shipment labels, pickup, tracking, cancellation | nested order shipments create/get/status/label/email/refresh/delete/pickup/cancel | `shipments ...` | Provider effects may commit on timeout; no blind write retries. Labels are binary. |
| Returns / RMA | order return request; returns list/get/approve/pickup/reject/received/refunded | `returns ...` | Enforce legal transitions; refund recording versus actual payment refund must be distinguished. |
| Customers, tags, notes, block/unblock | customers GET/detail/tags/notes/block/unblock | `customers ...` | PII output opt-in in automation; least-privilege reads and file permissions for exports. |
| Review moderation and replies | reviews list/get/approve/reject/featured/reply | `reviews ...` | Reply is customer-facing; require explicit requested text/action. |
| Coupons, gift cards, loyalty, segments, campaigns | coupons CRUD; gift card issue/enable/disable; loyalty program/members/adjust/referrals; segments CRUD; campaigns CRUD/send/schedule/pause/resume | `coupons ...`, `gift-cards ...`, `loyalty ...`, `segments ...`, `campaigns ...` | Monetary/points effects and mass send need explicit confirmation and idempotency. |
| Abandoned carts and recovery | abandoned-carts GET/detail/recovery-email | `carts ...` | Read is privacy-sensitive; recovery sends email. No bearer route currently. |
| Payment providers and test connection | settings/supported-providers; settings/payments GET/PUT/DELETE/test | `payments providers/configure/test` | Country/plan allowlist, test/live separation; secrets via stdin, never argv or logs. |
| Shipping providers and tax configuration | settings/shipping GET/PUT/DELETE; settings/tax GET/PUT | `shipping configure`, `tax configure` | Preserve encrypted credential owner; validate country/provider rules. |
| Tax IDs, attestations, arbitrage appeals | tax/submit and attestations; arbitrage appeal; migration-fast-path | `tax ...`, `billing appeal` | Legal attestations require human approval; not automatic setup defaults. |
| Subscription, invoices, upgrade/downgrade, promo, refund/cancel | subscription + billing/add-on endpoints; Stripe-hosted checkout/portal | `billing status/invoices/plan/...` | Human hosted checkout, named confirmation for financial changes; 402 has distinct meaning. |
| Domains, DNS validation, verification and detach | domains list/validate/create/delete/verify/refresh-status | `domains ...` | Ownership verification required; DNS provider integrations are separate authorization. |
| Team, invitations, roles, access | platform tenant invitations/team; mobile team proxy | `team ...` | Separate tenant from active store; owner/admin safeguards; revoked membership rechecked. |
| Security, SSO, API keys, devices and sessions | account MFA/sessions; auth-BFF session APIs; tenant SSO; API-key admin | `security ...`, `api-keys ...` | Never reuse emergency break-glass as CLI auth; delegated permissions must not mint broader keys. |
| Account profile/avatar/delete, store close | account endpoints; Next.js close/downgrade and platform deletion flows | `account ...`, `stores close` | Destructive workflows remain separately authorized; not part of unattended setup. |
| Notifications and preferences | notifications list/read/unread-count/read-all + preferences | `notifications ...` | Store preference changes versus user read state must stay distinct. |
| Audit and support tickets | audit list/export; tickets create/get/reply/status | `audit ...`, `tickets ...` | Audit read/export permission and PII handling; sending replies is an external effect. |
| Live customer support and platform support | Otto conversation REST + WebSocket tickets; platform-support proxy | `support ...` | Separate REST/stream clients and conversation permissions; not a generic marketplace route. |
| Help pages, platform announcements, geo/location | static help; platform notification/location endpoints; Next.js proxies | `help`, `announcements`, `locations ...` | Informational, not store provisioning steps. |
| White-label app purchase, Apple/Google signing credentials | app add-on + app-credentials + provider verification | `app ...` | Paid purchase, signing secrets, external store account approvals; explicit human authorization. |

## Findings to resolve before general unattended writes

1. **API keys do not yet provide a usable public integration.** `services/marketplace-api/cmd/marketplace-api/main.go` constructs the key service/cache/last-used worker and explicitly leaves public R/W authentication dormant. Ten defined scopes cover products, orders, customers, categories and coupons only. They cannot represent full setup, domains, team, secrets or billing. Fix the gateway and permission model before recommending keys as a workaround.
2. **Mobile bearer scope is unsuitable for arbitrary tenant selection.** `internal/auth/gip_verifier.go:tenantIDFromClaims` takes the first nonempty array claim. Browser `switch-tenant` is a separate membership-checked cookie flow. The CLI must expose the server-resolved tenant and refuse a store outside it. Future tenant selection belongs in the verified delegation exchange, never an `X-Tenant-Id` override.
3. **Mobile and browser subscription enforcement differ.** Web `RegisterAdmin` appends `SubscriptionStatusLoader` and `SubscriptionReadOnlyGate`; `RegisterAdminMobile` does not. Exposing all web operations under bearer auth by copying the mobile chain would widen behavior. Unify subscription and operation policy before extending CLI writes; regression-test inactive/read-only stores.
4. **Auth assurance and revocation need an explicit CLI policy.** Marketplace GIP verification uses `VerifyIDToken`, not `VerifyIDTokenAndCheckRevoked`. Auth-BFF handles device OTP and MFA separately. Possession of an ID token does not prove completion of that browser step-up. Current membership is checked via FGA, but identity-token revocation/assurance is not the same guarantee. Do not market bootstrap imports as consented least-privilege grants.
5. **API-key creation assumes a UUID user ID.** `internal/handlers/admin/apikeys_handler.go:parseUser` calls `uuid.Parse` on a GIP UID, while normal identity uses strings. Creation can reject legitimate users. Verify backing audit/created-by schema before fixing; no schema migration is included here.
6. **Some web reads lack an explicit FGA gate at registration.** Dashboard metrics and setup-progress/stream/WS are mounted without `RequireTenantRelation`, while the parent group supplies header auth/store/subscription gates only. Check handler-level checks and stream ticket validation before mirroring them. Route presence is not permission discovery.
7. **Platform endpoints are not a delegated public API.** Membership lookup accepts a forwarded UID; internal tenant/store mutations rely on trusted callers and handler-level FGA. Inspect edge/internal-secret policy before exposing any route. A CLI must never possess `PLATFORM_INTERNAL_AUTH_SECRET` or forge actor IDs.
8. **SSO is not uniformly complete.** `internal/handlers/public/sso_login.go:loginSAML` is a placeholder. CLI must not promise every enterprise provider can perform native login today; use the browser's supported path and surface unsupported providers.
9. **Store refresh deserves an isolation regression test before expanding access.** `internal/stores/middleware.go` singleflights on `store:<id>` while refresh also depends on tenant, and uses the shared successful result without rechecking `TenantID`. Concurrent requests from different tenants could share a result. This is a source-level risk requiring a controlled concurrent test and handler-level access tracing; no exploit or deployed exposure is claimed here.
10. **Payload contracts are distributed.** Existing static OpenAPI support is storefront-specific. Web routes, server actions, mobile routes and Go DTOs differ. A route index cannot substitute for typed command schemas, example/error fixtures and compatibility tests.

No unrelated fixes, production mutations, commits, pushes or deployment were performed. The new context endpoint must be routed to the admin marketplace engine by the owning infrastructure repository; deployed routing is unverified.

## Current authentication wire contracts

These contracts distinguish existing browser login from the new CLI bootstrap. Auth-BFF is a server-side cookie service; obtaining a GIP token and exchanging it for a browser session is not a delegated CLI grant.

| Route | Input / authentication | Success / important failures |
|---|---|---|
| `POST /auth/auto-login` | JSON `{id_token, expected_tenant_id, workspace_tenant}`. `expected_tenant_id` is the GIP identity-pool tenant; `workspace_tenant` is the commerce workspace. | `{data:{uid,email,tenant_id,mfa_required,email_otp_required}}`, plus a pending/full cookie as appropriate. Verify challenge flags before treating login as complete. See auth-BFF `autologin/handler.go` and `service.go`. |
| `GET /auth/session` | Browser session cookie | `{data:{user_id,email,tenant_id,store_id?}}`; rejects invalid session. The admin server forwards the cookie, not actor-supplied identity headers. |
| `POST /auth/mfa-challenge` | Pending MFA cookie + JSON `{code}` | Completes the existing pending-session MFA flow. Does not issue a scoped CLI grant. |
| `POST /auth/otp/verify`, `/auth/otp/resend` | Pending email-OTP cookie; verification JSON `{code}` | Existing new-device challenge. Available only when its dependencies are wired. |
| `POST /auth/switch-tenant` | Browser session cookie + JSON `{tenant_id}` | Checks target membership and re-mints the cookie. This does not change the tenant embedded in an imported bearer ID token. |
| `POST /auth/switch-store` | Browser session cookie + JSON `{store_id}` | Validates the chosen store and updates session context. Not a bearer-token store switch. |
| `POST /auth/logout` | Browser session cookie | Ends browser session; distinct from local CLI credential removal. |
| `GET /api/v1/sessions`, `DELETE /api/v1/sessions/:id` on auth-BFF | Existing session-management contract | Lists/revokes browser sessions. These are not the proposed CLI grant APIs. |
| `GET /api/v1/cli/context` (new) | `Authorization: Bearer <GIP ID token>`; GIP verification, nonempty workspace tenant, per-user rate limit, current FGA staff membership | `{data:{user_id,tenant_id,auth_method:"gip_bearer"}}`; `Cache-Control: no-store`. 401 invalid/expired/missing bearer; 404 missing tenant/denied membership; 500 FGA outage; 429 throttled. Identity headers are ignored. |
| `GET /api/v1/mobile/admin/stores` | Same existing bearer identity + live FGA staff check | `{data:[{id,name,slug,country_code,currency_code,status}]}`. Tenant is derived by the server. No request-supplied tenant ID. Empty list is distinct from permission failure. |
| `GET /api/v1/mobile/admin/stores/:storeId/...` | Existing bearer + tenant + rate limit + store ownership + endpoint role checks | Response/error/pagination is handler-specific. New CLI reads wrap the original JSON envelope without inventing pagination or flattening data. |
| `GET /api/v1/storefront/resolve-domain?domain=...` | Public domain lookup on the configured API origin | Existing resolver returns a store slug for a verified custom domain. This is a routing lookup, not permission to access that store. Match against the independently authorized stores list. |

The auth-BFF MFA-enrollment lookup currently logs a dependency error and treats MFA as disabled (`autologin/service.go:AutoLogin`). This fail-open branch must be addressed as part of auth assurance before using the browser session as proof of step-up for a delegated grant. The new CLI context endpoint does not claim to fix it.

## Automatic browser connection

The current `login ADMIN_URL` opens the canonical admin `/cli/login` page. That page reuses the existing sign-in form and checks a completed auth-BFF session, matching GIP identity/tenant and authorized store before approval. Browser JavaScript encrypts the token to the requesting CLI's ephemeral public key and posts it to its literal-loopback callback. The CLI validates origin, state, target, expiry and one-time use, then rechecks API identity/store access before saving the token. No new database schema or browser-cookie export is involved.

This local browser flow is implemented and tested; the device-grant/refresh system in the longer-term design remains a proposal. The implementation inherits existing GIP bearer authority rather than adding narrower per-operation grants. Production deployment and live account acceptance remain unverified.
