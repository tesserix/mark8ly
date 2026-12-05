# AWS Phase 2: Cognito sign-in, Postgres roles, admin on AWS — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Sellers and shoppers sign in with Cognito (email, verification code, own password) through mark8ly's
own pages; auth-bff and OpenFGA are gone from the AWS stack; the merchant admin runs at
`admin.dev.mark8ly.com` / `{slug}-admin.dev.mark8ly.com`; Sugarcoat's owner sets a password and sees all their data.

**Architecture:** marketplace-api gains `internal/auth` (port of auth-bff minus Zitadel) serving the **same
paths and response shapes** auth-bff serves today, so the admin app only changes where it points and its
login form. Identity calls go through one `identity.Provider` interface with a Zitadel implementation (GKE,
unchanged) and a Cognito one (AWS), chosen by `IDENTITY_PROVIDER`. Roles move to Postgres behind both existing
authz interfaces, chosen by `AUTHZ_BACKEND`. Existing user ids stay; a mapping table links Cognito `sub` to them.

**Tech Stack:** Go (`aws-sdk-go-v2/service/cognitoidentityprovider`, `sesv2`), Postgres, SST 4.17 (`sst.aws.CognitoUserPool`, `Nextjs`, `Router`), Next.js 16 admin/storefront, `@repo/aws-runtime`.

**Spec:** `docs/superpowers/specs/2026-12-05-aws-frontends-signin-design.md` (Phase 2).

## Global Constraints

- GKE prod keeps working: every new behaviour sits behind `IDENTITY_PROVIDER` (default `zitadel`), `AUTHZ_BACKEND` (default `fga`), `AUTH_ROUTES_ENABLED` (default false) or the `aws-runtime` env vars; services/auth-bff is not deleted until cutover.
- Secrets: SSM SecureString, per-name grants, never on a command line or in logs (`/AGENTS.md`).
- Email from development only through SES **sandbox** (verified recipients only). Prod email stays Resend; SES production access is a separate, optional application.
- The admin app's contract with the auth service (paths, JSON shapes, `Set-Cookie` forwarding, cookie format: AES-GCM JSON claims `uid,email,tenant_id,store_id,iat,exp,auth_context`, base64url) does not change.
- Development cookie name `m8dev_session`, domain `.dev.mark8ly.com`, its own key.
- Show `sst diff` before every deploy; commits only when the owner says so; no AI attribution.

## Review Focus

1. A seller who belongs to several tenants signs in: tenant selection (`workspace_tenant`, `switch-tenant`) must pick only tenants they are a member of — Task 3 test `switch-tenant refuses a non-member tenant`.
2. Cognito says "user not confirmed" / "password reset required" / "too many attempts": the login page must show a clear message and never a 500 — Task 5 tests per Cognito error.
3. The Postgres role check must give exactly the FGA answer for every relation in `model.fga`, including store roles inherited from the tenant and `can_sell_in_store` for cashiers — Task 1 table test covers every relation × role.
4. A Cognito user with no mark8ly mapping (signed up elsewhere, or mapping lost) must not get into anyone's tenant — Task 3 test `unmapped sub gets no session`.
5. A shopper of store A must not use their session on store B — existing `mp_customer_session` store scoping kept; Task 7 test `customer session for another store is refused`.

---

### Task 1: Roles in Postgres (`AUTHZ_BACKEND=postgres`)

**Files:**
- Create: `services/marketplace-api/migrations/0001xx_tenant_store_members.{up,down}.sql` (next free number)
- Create: `services/marketplace-api/internal/authz/pg/roles.go`, `roles_test.go` (integration, `-tags=integration`)
- Modify: `cmd/marketplace-api/main.go:602-607` (admin client), `internal/platform/server/main.go:169` (platform client), `pkg/config/config.go` (+test)

**Interfaces:**
- Produces: tables `tenant_members(tenant_id uuid, user_id text, role text check in (owner,admin,staff,viewer,cashier), created_at, primary key(tenant_id,user_id,role))`, `store_members(store_id uuid, user_id text, role text check in (owner,manager,staff,viewer), primary key(store_id,user_id,role))`; store→tenant comes from `stores.tenant_id` (no parent table).
- Produces: `pg.New(db *sql.DB) *Roles` implementing **both** `authz.Client` (`internal/authz/client.go:77-99`) and the platform `authz` client (`internal/platform/authz/authz.go:82-144`). `WriteStoreParent`/`DeleteStoreParent` are no-ops (parent is `stores.tenant_id`). Config `AUTHZ_BACKEND` = `fga` (default) | `postgres`.
- Rules = `infra/openfga/model.fga` exactly (hierarchy owner⊂admin⊂staff⊂viewer; member = viewer∪cashier; can_sell_in_store = cashier∪staff; store tenant_admin/tenant_owner inherited; can_edit_store_settings / can_manage_catalog per the model).

- [ ] **Step 1:** Integration test `TestRolesMatchModel`: a table of (seeded tuples, check, want) covering every tenant relation for each of the 5 roles, every store relation for each store role and for tenant owner/admin/staff/viewer/cashier via the parent, `ListMemberTenants`, `ListTenantMembers`, `DeleteTuple`, `GetRole` priority (owner first, cashier last). Run → FAIL (package missing).
- [ ] **Step 2:** Migration + `Roles` implementation (relations expanded in Go maps, one SQL query per check).
- [ ] **Step 3:** `make test-int` subset → PASS. Unit: config default `fga`.
- [ ] **Step 4:** `cmd/authz-import`: reads the `openfga` database `tuple` table (`OPENFGA_DATABASE_URL`), maps `user:<id>`→user_id, writes rows; email-keyed subjects (`user:<email>`) are written as-is and resolved by Task 9. Test with a fixture of the 19 dev tuples shape. Prints counts.

### Task 2: `identity.Provider` with Zitadel and Cognito implementations

**Files:**
- Create: `internal/platform/identity/provider.go`, `cognito.go`, `cognito_test.go`; adapt `internal/platform/zitadeladmin` to satisfy the interface (no behaviour change)
- Modify: `internal/platform/server/provider_wiring.go:55,139`, onboarding/invitation/auth/account/ssousers constructors to take `identity.Provider`

**Interfaces:**
- Produces:
  ```go
  type Provider interface {
      ProvisionStaff(ctx context.Context, email, first, last, password string) (userID string, err error)
      ResolveUserIDByEmail(ctx context.Context, email string) (string, error)
      SendPasswordResetCode(ctx context.Context, email string) error
      ResetPassword(ctx context.Context, email, code, newPassword string) error
      DeleteAccount(ctx context.Context, userID string) error
  }
  ```
  Config `IDENTITY_PROVIDER` = `zitadel` (default) | `cognito`; Cognito needs `COGNITO_SELLER_POOL_ID`, `COGNITO_SELLER_CLIENT_ID`.
- Cognito `ProvisionStaff`: `AdminCreateUser` (email, `email_verified=true` — onboarding already verified the address by magic link, `MessageAction=SUPPRESS`) + `AdminSetUserPassword(Permanent=true)`; returns the **mark8ly user id**: for a new user the Cognito `sub`, recorded in `auth_identities` (Task 3); an existing email returns its mapped id. Password-policy errors map to the same errors `password_policy.go` returns today.
- Reset: the email-code flow (`ForgotPassword` / `ConfirmForgotPassword`); the admin app's reset pages switch from oob-code links to "enter the code we emailed" (Task 6).

- [ ] **Step 1:** Unit tests with a fake Cognito client: provision new user (create + set password, suppressed message), provision existing email (no create, returns mapped id), password too weak → mapped error, reset happy path, reset wrong code → mapped error, delete removes the Cognito user. → FAIL.
- [ ] **Step 2:** Implement; zitadeladmin gains thin adapters; existing platform tests stay green.
- [ ] **Step 3:** `go test ./internal/platform/...` → PASS.

### Task 3: `internal/auth` — sessions and seller sign-in (port of auth-bff)

**Files:**
- Create: `services/marketplace-api/internal/auth/session/` (port `services/auth-bff/internal/session` cookie + handlers), `internal/auth/signin/` (port `autologin`, `usermfa`, `emailotp`, `loginotp`, `deviceguard`, `geoip`, `usersessions`, `adminhandoff`, `audit`, `notify` → call the in-process notification sender instead of HTTP)
- Create: migration `auth_identities(cognito_sub text primary key, pool text, user_id text not null, email text not null, created_at)` and auth-bff's `user_sessions`, `user_mfa`, `user_email_otp` tables (same columns as auth-bff migrations 0002–0005) in the marketplace database
- Modify: `cmd/marketplace-api/main.go` mount under `AUTH_ROUTES_ENABLED`

**Interfaces:**
- Consumes: `identity.Provider` (Task 2), `pg.Roles` / FGA client (Task 1).
- Produces routes, same paths/shapes as auth-bff (`services/auth-bff/cmd/server/main.go:423-478`): `GET /auth/session`, `POST /auth/logout`, `/auth/switch-tenant`, `/auth/switch-store`, `/auth/otp/verify`, `/auth/otp/resend`, `/auth/mfa-challenge`, `GET /auth/me/providers` (returns `["password"]`), `POST /auth/mint-from-admin-handoff`, `/api/v1/sessions` (GET, DELETE `:id`), `/api/v1/mfa/{status,enable,verify,disable}`, internal `POST /internal/mint-session`, `DELETE /internal/users/:id`, `GET /internal/users/:id/display-name`, `GET /internal/users/:id/providers`.
- New: `POST /auth/login {email, password, workspace_tenant?}` → Cognito `InitiateAuth(USER_PASSWORD_AUTH)` → look up `auth_identities` by `sub` → autologin sequence → the same normalised outcomes the admin expects (`lib/auth/login-response.ts:32-37`): `complete{callbackUrl}` | `mfa_required` | `email_otp_required` | `handoff{handoffUrl}`. Cognito errors → `{error: "invalid_credentials" | "not_confirmed" | "reset_required" | "too_many_attempts"}` with 401/403/429.
- Geo for the device guard reads `cloudfront-viewer-country` first when `AUTH_ROUTES_ENABLED` (fixes review minor #9 for this path).

- [ ] **Step 1:** Port auth-bff's existing tests for each package with imports rewritten; add: `unmapped sub gets no session`, `switch-tenant refuses a non-member tenant`, `login maps each Cognito error` (4 cases), `cookie round-trips with auth-bff's format` (decrypt a cookie produced by auth-bff's encoder with the same key). → FAIL.
- [ ] **Step 2:** Port code; replace FGA retry loop's client with the configured authz client.
- [ ] **Step 3:** `go test ./internal/auth/...` + integration tests for the session registry and OTP tables → PASS.

### Task 4: Mobile routes and Zitadel verifier on AWS

**Files:** `cmd/marketplace-api/main.go:1844-1851`, `wiring_mobile_verifier.go`, `wiring_sso.go`

- [ ] **Step 1:** Test: with `IDENTITY_PROVIDER=cognito`, mobile auth routes answer `503 {"error":"mobile_sign_in_unavailable"}` and SSO routes stay unmounted. → FAIL → implement → PASS. (Mobile apps are out of scope until after the migration.)

### Task 5: Admin app on the new auth routes

**Files:**
- Modify: `apps/admin/lib/api/auth-bff.ts` (Zitadel login → `POST /auth/login`), `app/login/*` (form posts email + password; remove IdP buttons when `NEXT_PUBLIC_AUTH_PROVIDER=cognito`), password-reset pages (code entry), `middleware.ts:476-480` (post-login redirect via `splitMark8lyHost` — review minor #8), `instrumentation.ts` + middleware `ensureAwsRuntime` (as Phase 1 Task 5)
- Hide behind `NEXT_PUBLIC_PLATFORM_SUPPORT_ENABLED` (default true on GKE, false on AWS): `(admin)/support/platform/*`, `api/platform-announcements`.
- Tests: `apps/admin` vitest for `login-response` mapping of the four new error codes, redirect helper for `admin.dev.mark8ly.com` → `{slug}-admin.dev.mark8ly.com`.

- [ ] **Step 1:** Failing tests (error-code messages, dev redirect). **Step 2:** implement. **Step 3:** `npx vitest run` + `tsc` + `next build` without AWS env → PASS.

### Task 6: Onboarding sign-up on Cognito

**Files:** `apps/onboarding/app/onboarding/actions.ts:267` (`completeOnboardingWithZitadel` → provider-neutral name), copy on the set-password step; platform onboarding `Complete` already goes through `identity.Provider` (Task 2).

- [ ] **Step 1:** Test (onboarding unit): completing sign-up posts password + names and lands on `/welcome` whose CTA uses `NEXT_PUBLIC_ADMIN_URL_TEMPLATE`. **Step 2:** implement. **Step 3:** PASS.

### Task 7: Storefront shopper sign-in on Cognito

**Files:** `apps/storefront/lib/auth/auth-bff-customer.ts` → calls marketplace-api `/auth/customer/{login,register,verify-email,forgot,reset}`; create `internal/auth/customer/` using the **shoppers** pool (`SignUp`, `ConfirmSignUp`, `InitiateAuth`, `ForgotPassword`, `ConfirmForgotPassword`); `customer-session.ts` unchanged (still mints `mp_customer_session` after a store membership check).

- [ ] **Step 1:** Go tests with a fake Cognito: register → code sent; verify; login returns `{uid,email}`; unconfirmed login → `not_confirmed`. Storefront test: `customer session for another store is refused` (existing middleware). **Step 2:** implement. **Step 3:** PASS.

### Task 8: SST — Cognito, SES sandbox, admin site, drop OpenFGA

**Files:** `infra/aws/sst.config.ts`, `README.md`

- [ ] **Step 1: Email.** `aws.sesv2.EmailIdentity` for `dev.mark8ly.com` (DKIM records in the Route 53 zone via SST `dns`), configuration set with bounce/complaint → SNS; verified recipient identities for the owner's test addresses (listed in a gitignored `infra/aws/dev-recipients.json`, never in git). marketplace-api notification sender gets an SES implementation selected by `EMAIL_PROVIDER=ses` (test with a fake SESv2 client).
- [ ] **Step 2: Cognito.** `sst.aws.CognitoUserPool("Sellers")` and `("Shoppers")`: username = email, auto-verify email, password policy ≥ today's Zitadel policy, `USER_PASSWORD_AUTH` enabled, email via SES `noreply@dev.mark8ly.com`, deletion protection in prod. One app client each, no secret (server-side only calls). Grants: API Lambdas and Backend get `cognito-idp:Admin*` on the sellers pool and the specific `Admin*` calls on shoppers only.
- [ ] **Step 3: Admin site.** Spike first (one step): can one CloudFront distribution serve `*.dev.mark8ly.com` and route `*-admin.dev.mark8ly.com` and `admin.dev.mark8ly.com` to the admin server? SST `Router` host patterns are regex-matched (`router.ts:2192`); try `Router` with storefront + admin routes. If it works: storefront and admin behind one Router. If not: admin hosts move to `{slug}.admin.dev.mark8ly.com` (separate wildcard, separate distribution) and Task 5's host rules gain that shape — **stop and ask the owner before that change**.
- [ ] **Step 4: Settings.** API Lambdas/Backend: `IDENTITY_PROVIDER=cognito`, `AUTHZ_BACKEND=postgres`, `AUTH_ROUTES_ENABLED=true`, pool ids, `SESSION_COOKIE_NAME=m8dev_session`, `SESSION_COOKIE_DOMAIN=.dev.mark8ly.com`, new SSM params `auth/session-encrypt-key`, `auth/email-otp-pepper`. Admin site: `AUTH_BFF_URL` = admin API URL, `NEXT_PUBLIC_AUTH_PROVIDER=cognito`, the Phase 1 aws-runtime vars. Remove the `openfga` container and `OpenfgaMigrate` task once `AUTHZ_BACKEND=postgres` is live.
- [ ] **Step 5:** `sst diff` → owner approves → deploy.

### Task 9: Data — import roles, link existing users

**Files:** `cmd/link-user/main.go` (+test), README.

- [ ] **Step 1:** Run `authz-import` (Task 1) against development; compare: every FGA tuple has a row (19 → N rows, counts printed).
- [ ] **Step 2:** `link-user --email <e> --user-id <existing id>`: `AdminCreateUser` in the sellers pool (Cognito sends the "set your password" email through SES), insert `auth_identities`, rewrite any email-keyed `tenant_members`/`store_members` rows for that email to the user id. Test with fakes: creates user, mapping row, rewrites email-keyed rows, idempotent second run.
- [ ] **Step 3:** Owner supplies the list (Sugarcoat owner + team, owner's demo-store accounts) and verifies those recipients in SES sandbox; run it.

### Task 10: End-to-end (Phase 2 done)

- [ ] Fresh sign-up on `dev.mark8ly.com` with a verified test address: verification email arrives, password set, `/welcome` → `{slug}-admin.dev.mark8ly.com` sign-in works, dashboard loads.
- [ ] Sugarcoat owner (with their agreement): set-password email arrives, sign-in, orders/products/team visible.
- [ ] Wrong password, unconfirmed user, password reset by code: each shows its message, no 5xx.
- [ ] Shopper register + verify + login on `sugarcoat.dev.mark8ly.com`; session not valid on `the-bondi-store.dev.mark8ly.com`.
- [ ] CloudWatch: no 5xx, no `aws-runtime` refusals; OpenFGA container gone; Backend task smaller (0.25 vCPU / 512 MB) if the workers fit.

## Out of this plan

SES production access for prod (application in progress separately), mobile apps, tenant SSO, custom domains on AWS, CSV import on S3, review minors #7, #10, #12 from Phase 1.
