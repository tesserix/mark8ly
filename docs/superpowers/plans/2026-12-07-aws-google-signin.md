# Google sign-in on AWS (Cognito stack) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** "Continue with Google" for sellers (admin, sign-in only) and shoppers (storefront, sign-in or sign-up) on the AWS stack, handled by marketplace-api itself.

**Architecture:** marketplace-api seals the OAuth state (AES-GCM) and does the code exchange and id_token verification (go-oidc, already a dependency), so the client secret lives only there. Google returns to one fixed Next route, `https://admin.<base>/auth/google/callback`; sellers finish there through the same `autologin.CompleteForProvider` a password login uses; shoppers are handed to `{slug}.<base>` with a 30-second single-use code that the storefront redeems.

**Tech Stack:** Go (gin, go-oidc v3, aws-sdk-go-v2 cognitoidentityprovider), Next.js (admin, storefront), SST (infra/aws).

**Spec:** owner-approved design in chat, 2026-12-07 (recorded in memory `aws-social-signin-deferred`). Summary of the decisions, binding:
- Reuse the existing Google OAuth client (Zitadel's); id and secret in SSM `/mark8ly/<stage>/google/client-id`, `google/client-secret`. Google only, no Apple. Mobile out of scope.
- Sellers: sign-in only. Email must resolve to an existing seller (`auth_identities`, seller pool). No match → error `no_account`. Every gate of a password login still applies (membership, TOTP, new-device email OTP, multi-tenant picker).
- Shoppers: existing shopper-pool account by email → sign in; none → create it (email verified, no Cognito email sent). A shopper `UNCONFIRMED` from an abandoned password sign-up is deleted and recreated (Google has verified the address), the same way `register` already treats it.
- A verified Google email signs into the existing account with that email (no separate linking step).

## Global Constraints

- Never log tokens, codes, state, client secret or email addresses at info level; errors go through `SanitizeForLog` / the existing patterns. The log-shipping guard (`scripts/ci/verify-logging-smoke.sh`) must pass.
- Feature is off unless `GOOGLE_CLIENT_ID` is set (marketplace-api) and `NEXT_PUBLIC_GOOGLE_SIGNIN=true` (apps). With it off, behaviour is exactly today's.
- Internal endpoints are gated by `X-Internal-Auth` like `/auth/login`.
- No AI attribution in commits.
- Go: `gofmt`, `go vet`, existing coverage floors. TS: the app's existing test runner (vitest) and `check-types`.

## Review Focus

1. A state whose binding cookie is missing or different is refused (login CSRF), and an expired state (> 10 minutes) is refused.
2. A replayed shopper handoff code is refused the second time; an expired one (> 30 s) is refused.
3. `return_to` can only be an admin host (`admin.<base>`, `{slug}-admin.<base>`) for sellers, and only the same store's host for shoppers; anything else falls back to the default page.
4. A Google account with `email_verified=false` gets `email_not_verified` and no account is created.
5. A seller with TOTP enabled who signs in with Google still gets the authenticator step, not a session.

---

### Task 1: marketplace-api Google sign-in

**Files:**
- Create: `services/marketplace-api/internal/auth/google/{state.go,client.go,handler.go,handoff.go}` and `_test.go` files beside them.
- Create: migration `services/marketplace-api/migrations/000160_google_handoff_codes.{up,down}.sql`.
- Modify: `services/marketplace-api/pkg/config/config.go` (+ test), `services/marketplace-api/cmd/marketplace-api/wiring_auth.go`, `services/marketplace-api/internal/auth/customer/` (shopper ensure-account helper).

**Interfaces (produced, later tasks rely on these exactly):**
- Config: `GoogleClientID` (`GOOGLE_CLIENT_ID`), `GoogleClientSecret` (`GOOGLE_CLIENT_SECRET`), `GoogleRedirectURL` (`GOOGLE_REDIRECT_URL`, e.g. `https://admin.dev.mark8ly.com/auth/google/callback`). Enabled iff client id non-empty; then secret and redirect URL are required (config validation error otherwise).
- `POST /auth/google/start` (internal secret; mounted on BOTH admin and storefront engines). Body `{"kind":"seller"|"shopper","store_slug":"<slug, shopper only>","return_to":"<absolute URL>"}`. 200 `{"auth_url":"https://accounts.google.com/...","binding":"<random, base64url>"}`. The caller sets `binding` as an httpOnly cookie `m8_google_bind` on `.<base>` (10 min).
- `POST /auth/google/callback` (internal secret; admin engine). Body `{"code":"...","state":"...","binding":"<cookie value>"}`.
  - Seller: same response shape and Set-Cookie behaviour as `POST /auth/login` (session, `mfa_required`, `email_otp_required`, pending cookies), plus `"kind":"seller","return_to":"..."`.
  - Shopper: 200 `{"kind":"shopper","store_slug":"...","return_to":"...","handoff_code":"..."}`.
  - Errors: 400/401 JSON `{"error":{"code":"<code>"}}` with codes `invalid_state`, `email_not_verified`, `no_account`, `google_failed`, `not_member` (seller with no tenant).
- `POST /auth/google/redeem` (internal secret; storefront engine). Body `{"handoff_code":"...","store_slug":"..."}` → 200 `{"uid":"<shopper cognito sub>","email":"..."}`; 400 `invalid_code` if bad, expired, replayed, or for another store.

**Decisions:**
- State = AES-GCM over JSON `{kind, store_slug, return_to, nonce, code_verifier, binding_hash, exp}`; key derived (HKDF-SHA256, info `"mark8ly google state v1"`) from `SESSION_ENCRYPT_KEY`. The binding cookie value is compared by hash in constant time.
- PKCE S256; `prompt=select_account`; scopes `openid email profile`.
- id_token verified with `oidc.NewProvider(ctx, "https://accounts.google.com")` verifier (aud = client id), nonce checked, `email_verified` must be true. Exchange and verify sit behind small interfaces so tests use a fake.
- Seller: `identity.Cognito.ResolveUserIDByEmail` (seller pool); empty → `no_account`. Then `autologin.Service.CompleteForProvider` with `AuthContext`/provider `"google"`.
- Shopper ensure: `AdminGetUser` (username = email) → `sub`; `UserNotFoundException` → `AdminCreateUser` (`email_verified=true`, `MessageAction=SUPPRESS`); `UNCONFIRMED` → `AdminDeleteUser` then create. Shopper app client unchanged; marketplace-api's role needs `cognito-idp:AdminGetUser/AdminCreateUser/AdminDeleteUser` on the shopper pool (Task 2).
- Handoff code = AES-GCM (same key family, info `"mark8ly google handoff v1"`) over `{jti, uid, email, store_slug, exp(+30s)}`; redeem inserts `jti` into `google_handoff_codes(jti text primary key, expires_at timestamptz)`; a conflict means replay. Old rows deleted opportunistically on insert (`DELETE ... WHERE expires_at < now() - interval '1 hour'`).
- `return_to` validated server-side at start (seller: host `admin.<base>` or `*-admin.<base>`, https; shopper: host `{store_slug}.<base>`, https), using the base derived from `GOOGLE_REDIRECT_URL`'s host minus `admin.`.

**Tests (Go, fake Google + fake Cognito):** state round-trip; tampered/expired state; binding mismatch; unverified email; seller no_account; seller TOTP → `mfa_required` with no session cookie; seller happy path sets session; shopper new account created with suppressed message; shopper UNCONFIRMED recreated; handoff redeem ok once, replay refused, wrong store refused, expired refused; return_to rejection for foreign hosts; config validation (id without secret fails).

- [ ] Write the tests above, watch them fail, implement, watch them pass.
- [ ] `go build ./... && go vet ./... && go test ./...` in services/marketplace-api; gofmt clean; `bash scripts/ci/verify-logging-smoke.sh` passes.
- [ ] Commit `feat(auth): Google sign-in in marketplace-api for the Cognito stack`.

### Task 2: infra (SST)

**Files:** `infra/aws/sst.config.ts`.
- Add `GOOGLE_CLIENT_ID: "google/client-id"`, `GOOGLE_CLIENT_SECRET: "google/client-secret"` to the marketplace secrets map, and `GOOGLE_REDIRECT_URL: https://admin.${base}/auth/google/callback` to `marketplaceEnv`.
- Grant the marketplace API functions and Backend task `cognito-idp:AdminGetUser`, `AdminCreateUser`, `AdminDeleteUser` on the shopper pool ARN.
- Set `NEXT_PUBLIC_GOOGLE_SIGNIN: "true"` for the admin and storefront builds (beside `NEXT_PUBLIC_AUTH_PROVIDER`).
- [ ] Typecheck the config the way the repo does; commit `feat(aws): Google sign-in settings and shopper-pool grants`.
- Deploy is NOT part of this task (the owner creates the SSM parameters first; a missing parameter stops the API from starting).

### Task 3: admin app

**Files:** `apps/admin/app/auth/idp/actions.ts` (Cognito branch), new `apps/admin/app/auth/google/callback/route.ts`, `apps/admin/components/auth/SignInForm.tsx`, `apps/admin/lib/config.ts`, `apps/admin/lib/auth/google-sign-in-admin.ts` (error codes), tests beside them.
- Button shown when `isCognito && NEXT_PUBLIC_GOOGLE_SIGNIN === "true"` (Zitadel path unchanged).
- Start (seller): server action calls marketplace-api `POST /auth/google/start` `{kind:"seller", return_to}` (return_to = the page's validated `returnUrl` or `https://admin.<base>/`), sets `m8_google_bind` (httpOnly, Secure, SameSite=Lax, domain = the session cookie domain, max-age 600), returns `auth_url` for a full-page navigation.
- Callback route: reads `code`, `state`, `error` and the cookie; clears the cookie; calls `/auth/google/callback`.
  - `kind:"seller"`: forward Set-Cookie exactly as the password login does, then the same outcome handling as `signInWithPassword` (MFA → the existing challenge UI, email OTP → existing, multiple tenants → `/pick-tenant`, else `return_to`).
  - `kind:"shopper"`: 303 to `https://<store_slug>.<base>/auth/google/finish?code=<handoff_code>&return_to=<return_to>`.
  - Errors / Google `error` param: 303 to `/login?error=<code>` (seller) or the store's `/sign-in?error=<code>` when the state named a store (marketplace-api returns `store_slug` in error bodies when known; otherwise admin `/login`).
- Messages for `no_account` ("There's no mark8ly seller account for this Google email. Sign up to create your store."), `email_not_verified`, `invalid_state` ("That sign-in link expired. Try again."), `google_failed`.
- [ ] Tests for the route's three branches and the error mapping; `check-types`; commit `feat(admin): Google sign-in on the Cognito stack`.

### Task 4: storefront

**Files:** `apps/storefront/app/auth/idp/actions.ts` / `lib/auth/google-sign-in.ts` (Cognito branch), new `apps/storefront/app/auth/google/finish/route.ts`, `components/auth/CustomerSignInForm.tsx`, `components/auth/CreateAccountForm.tsx`, error messages, tests.
- Button shown when `isCognito() && NEXT_PUBLIC_GOOGLE_SIGNIN === "true"`, on sign-in and create-account.
- Start: server action calls the storefront engine's `/auth/google/start` `{kind:"shopper", store_slug, return_to}` (return_to keeps the existing `dest` allowlist), sets `m8_google_bind` on `.<base>`, returns `auth_url`.
- Finish route: `POST /auth/google/redeem` `{handoff_code, store_slug}` → `{uid,email}` → `completeCustomerSignIn` (same path as password sign-in, including membership/join and loyalty side effects) → redirect to `return_to` (same-store only) or `/account`. Failure → `/sign-in?error=<code>`.
- [ ] Tests for finish success, bad code, foreign return_to; `check-types`; commit `feat(storefront): Google sign-in on the Cognito stack`.
