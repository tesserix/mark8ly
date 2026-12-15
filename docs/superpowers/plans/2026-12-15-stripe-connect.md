# Stripe one-click connection Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A seller outside India connects Stripe by signing in to Stripe and approving, with no keys typed; Mark8ly charges, refunds and receives webhooks on the seller's own Stripe account, with no application fee.

**Architecture:** Stripe Connect **Standard** accounts via OAuth. The seller owns the account; Mark8ly calls Stripe with its platform secret key plus the `Stripe-Account: acct_…` header (direct charges, no `application_fee_amount`). A store's `payment_gateway_configs` row records `stripe_account_id` instead of keys. Connected-account events arrive at one platform Connect webhook and are routed to the store by account id, then handled by the existing webhook processor.

**Tech Stack:** Go (gin, gorm; the merchant Stripe client is hand-rolled `net/http` in `internal/payment/stripe.go`, not stripe-go), Next.js admin and storefront, SST (`infra/aws/sst.config.ts`), SSM.

**Spec:** `docs/superpowers/specs/2026-12-14-payments-design.md` (sections "Stripe: one click, and more than cards", Constraints). Plan A is `docs/superpowers/plans/2026-12-15-razorpay-guided-setup.md`; do Plan A's Task 1 first (it fixes the shared save path this plan writes through).

## Global Constraints

- No application fee, ever: no `application_fee_amount` / `application_fee_percent` / `transfer_data` in any Stripe request (spec anti-goal).
- Platform credentials in SSM only (AGENTS.md), read through `SSM_ENV` relative paths: `stripe/connect-secret-key`, `stripe/connect-client-id`, `stripe/connect-webhook-secret` under `/mark8ly/<stage>/`. Never logged, never in plain Lambda env.
- Each Lambda environment stays under AWS's 4 KB (the deploy's `validateLambdaEnvironment` enforces it; production MarketplaceAdmin was 3,806 bytes on 2026-12-15).
- OAuth: `https://connect.stripe.com/oauth/authorize?response_type=code&client_id=…&scope=read_write&state=…&redirect_uri=…`; token exchange `POST https://connect.stripe.com/oauth/token` (`grant_type=authorization_code`, `code`, basic auth platform secret key); disconnect `POST https://connect.stripe.com/oauth/deauthorize` (`client_id`, `stripe_user_id`).
- Redirect URI (must be registered in Stripe exactly): `https://admin.<base>/payments/stripe/callback` (`dev.mark8ly.com` and `mark8ly.com`).
- State: base64url JSON `{store_id, tenant_id, user_id, exp}` + HMAC-SHA256, key = HMAC-SHA256(`SESSION_ENCRYPT_KEY`, `"stripe-connect-state"`); valid 15 minutes; single tenant check on completion.
- Connect webhook public URL: `https://api.<base>/api/v1/webhooks/stripe-connect`; events: `checkout.session.completed`, `payment_intent.succeeded`, `payment_intent.payment_failed`, `charge.refunded`, `account.application.deauthorized`.
- Existing key-connected Stripe sellers keep working unchanged until they switch (spec).

## Owner prerequisites (Task 0 — a person, not code; blocks Tasks 6-7 going live, not their build)

- [ ] In the Tesserix Stripe account: Settings → Connect → enable Connect, platform profile "marketplace/SaaS, sellers own their accounts", **Standard** accounts, OAuth enabled.
- [ ] Add both redirect URIs above (test mode: dev; live mode: production).
- [ ] Create a Connect webhook endpoint per mode ("Listen to events on Connected accounts") at the URL above with the five events.
- [ ] Put the platform secret key (or a restricted key with Connect read/write, Checkout, PaymentIntents, Refunds), the `ca_…` client id and the endpoint's `whsec_…` into SSM SecureString `/mark8ly/<stage>/stripe/connect-*` in each account, through the console.

## Rulings

- Spec: "Checkout uses Stripe's automatic payment methods instead of card only". Hosted Checkout Sessions (`stripe.go` CreateCheckoutSession) already send no `payment_method_types`, so Stripe's dashboard-chosen methods already show. Only the no-Origin PaymentIntent fallback needs `automatic_payment_methods[enabled]=true` (Task 5). The storefront's static `["card"]` label list is left as is.
- Standard accounts via OAuth (not Express/Custom, not Account Links): the seller owns the account and can sign in to an existing one, which is what the spec asks for.
- The OAuth callback lands on the canonical admin host (Stripe needs one fixed URI), which then redirects to the store's `{slug}-admin` host.

## Review Focus

1. A forged or replayed `state` (other tenant's store id, expired, tampered) must be refused with no row change — pinned in Task 3.
2. A Connect webhook for an unknown `account` must return 200 and change nothing (Stripe would otherwise retry for days) — pinned in Task 6.
3. A seller who disconnects in their own Stripe dashboard (`account.application.deauthorized`) must have the row deactivated so checkout stops offering Stripe — pinned in Task 6.
4. Switching a key-connected seller to one-click must delete the stored keys only after the token exchange succeeds — pinned in Task 3.
5. Refunds of orders paid before the switch must still work (they were charged on the same seller account) — pinned in Task 4.

---

### Task 1: Schema and platform config

**Files:**
- Create: `services/marketplace-api/migrations/0001xx_payment_gateway_stripe_account.up.sql` / `.down.sql` (next free number)
- Modify: `services/marketplace-api/pkg/config/config.go`
- Modify: `infra/aws/sst.config.ts` (`marketplaceSecrets`)
- Test: `services/marketplace-api/pkg/config/config_test.go`

**Interfaces:**
- Produces: column `payment_gateway_configs.stripe_account_id VARCHAR(64) NULL` with a partial unique index where not null; `api_key_encrypted` becomes nullable-with-default `''` (Connect rows have no key).
- Produces: `Config.StripeConnectSecretKey`, `StripeConnectClientID`, `StripeConnectWebhookSecret` (`envconfig` names `STRIPE_CONNECT_SECRET_KEY`, `STRIPE_CONNECT_CLIENT_ID`, `STRIPE_CONNECT_WEBHOOK_SECRET`, default ""); `func (c Config) StripeConnectEnabled() bool` = all three non-empty.

- [ ] **Step 1:** Test `TestStripeConnectEnabledNeedsAllThree` (each one empty ⇒ false).
- [ ] **Step 2:** Run, FAIL. **Step 3:** Implement config + migration; add the three entries to `marketplaceSecrets` **only when** a `STRIPE_CONNECT` flag in `sst.config.ts` (`const stripeConnect: Record<string, boolean> = { development: false, production: false }`) is true for the stage, so deploys don't fail before Task 0's parameters exist. **Step 4:** `go test ./pkg/config/` and `node --test infra/aws/scripts/*.test.mjs` PASS. **Step 5:** Commit `feat(payments): schema and config for Stripe Connect`.

### Task 2: Stripe gateway on a connected account

**Files:**
- Modify: `services/marketplace-api/internal/payment/stripe.go`, `internal/payment/resolver.go`
- Test: `services/marketplace-api/internal/payment/stripe_connect_test.go`

**Interfaces:**
- Produces: `func NewStripeConnectGateway(platformKey, accountID, mode string) *StripeGateway`; every request from a gateway with an account id carries header `Stripe-Account: <accountID>` (one private `authorize(req)` replaces the four `SetBasicAuth` calls).
- Produces: `func NewGatewayForConfig(provider, apiKey, secretKey, mode, stripeAccountID, platformKey string) (Gateway, error)` — Connect when `provider=="stripe" && stripeAccountID != ""`, else `NewGateway`.

- [ ] **Step 1:** Tests with `httptest`: `TestStripeConnect_SendsAccountHeaderOnEveryCall` (checkout session, intent, capture, refund each see `Stripe-Account: acct_123` and basic auth platform key); `TestStripeConnect_NeverSendsApplicationFee` (no request form contains `application_fee` or `transfer_data`); `TestStripeKeyGateway_Unchanged` (no `Stripe-Account` header for a key gateway).
- [ ] **Step 2-4:** FAIL → implement → PASS. **Step 5:** Commit `feat(payments): Stripe gateway on a connected account`.

### Task 3: Connect, complete, switch and disconnect (admin API)

**Files:**
- Create: `services/marketplace-api/internal/handlers/admin/stripe_connect.go`, `stripe_connect_state.go`
- Modify: `services/marketplace-api/internal/handlers/admin/routes.go` (mount under the store's settings group, owner role like `PUT /settings/payments/:provider`), `cmd/marketplace-api/main.go` (wire config)
- Modify: `route-manifest.json` (regenerate: `go test ./internal/routemanifest -run TestRouteManifestMatchesMountedRoutes -update`)
- Test: `services/marketplace-api/internal/handlers/admin/stripe_connect_test.go`

**Interfaces:**
- Consumes: `NewStripeConnectGateway` (Task 2); Plan A Task 1's save behaviour.
- Produces routes:
  - `POST /settings/payments/stripe/connect` → `{"url": "<authorize URL>"}` (409 `connect_unavailable` when `!StripeConnectEnabled()`; 400 when the store's country does not list `stripe`).
  - `POST /settings/payments/stripe/connect/complete` body `{code, state}` → `{"data": <masked payment config incl. "connection":"connect","stripe_account_id":"acct_…"}`.
  - `DELETE /settings/payments/stripe/connect` → 204 after `oauth/deauthorize`; row deleted.
- Produces: `signConnectState(...)` / `verifyConnectState(token string, now time.Time) (connectState, error)`.

- [ ] **Step 1:** Tests: state round-trip; tampered, expired (16 min), other-tenant state ⇒ 400 `invalid_state` and no DB change; `complete` with a fake token endpoint returning `{"stripe_user_id":"acct_1","livemode":true}` ⇒ row `stripe_account_id=acct_1, mode=live, is_active=true`, keys cleared and their secret references destroyed; token endpoint 400 ⇒ 400 `connect_failed` and an existing key row untouched (Review Focus 4); existing key seller's per-store webhook endpoint deleted best-effort (`stripewebhook` with the old key) before the keys are destroyed.
- [ ] **Step 2-4:** FAIL → implement → PASS (`go test ./internal/handlers/admin/ ./internal/routemanifest/`). **Step 5:** Commit `feat(payments): connect Stripe by OAuth`.

### Task 4: Use the connected account everywhere a gateway is built

**Files:**
- Modify (add `StripeAccountID string \`gorm:"column:stripe_account_id"\`` to each projection and build with `NewGatewayForConfig`): `internal/handlers/storefront/checkout_ext.go` (~:1503-1527 and its row type ~:1616), `internal/handlers/storefront/payment_methods.go` (row ~:23-37), `internal/orderrefund/resolver.go` (~:135-169), `internal/giftcard/gateway_resolver.go` (~:16-56), `internal/handlers/admin/settings.go` (`PaymentGatewayConfig` + `toPaymentResponse` adds `connection` and `stripe_account_id`)
- Modify: `cmd/marketplace-api/main.go` (pass the platform key to these resolvers)
- Test: `internal/handlers/storefront/checkout_ext_test.go`, `internal/orderrefund/resolver_creds_test.go`, `internal/giftcard/*_test.go`

- [ ] **Step 1:** Tests: a Connect row ⇒ checkout creates the session with `Stripe-Account` (fake Stripe); refund resolver returns a Connect gateway for the same row (Review Focus 5: an order paid with keys on that account refunds through Connect with the same `payment_intent` id); a Connect row is "configured" for `payment_methods` even with empty `api_key_encrypted`.
- [ ] **Step 2-4:** FAIL → implement → PASS. **Step 5:** Commit `feat(payments): checkout, refunds and gift cards on connected Stripe accounts`.

### Task 5: Automatic payment methods on the PaymentIntent fallback

**Files:** Modify `internal/payment/stripe.go` (`CreateIntent`); Test `internal/payment/stripe_test.go`.

- [ ] **Step 1:** `TestStripeCreateIntent_AutomaticPaymentMethods`: form has `automatic_payment_methods[enabled]=true` and no `payment_method_types`. **Step 2-4:** FAIL → implement → PASS. **Step 5:** Commit `feat(payments): automatic payment methods on Stripe PaymentIntents`.

### Task 6: Connect webhooks

**Files:**
- Create: `services/marketplace-api/internal/handlers/storefront/webhooks_connect.go`
- Modify: `internal/handlers/storefront/routes.go` (`POST /webhooks/stripe-connect`), `route-manifest.json`
- Create: `apps/storefront/app/api/v1/webhooks/stripe-connect/route.ts` (forward raw body + `Stripe-Signature`, same as `[storeSlug]/[provider]/route.ts`)
- Test: `internal/handlers/storefront/webhooks_connect_test.go`, `apps/storefront/app/api/v1/webhooks/stripe-connect/route.test.ts`

**Interfaces:**
- Consumes: `processWithConfig(c, ctx, "stripe", body, cfg)`; build `cfg` from the row found by `stripe_account_id = event.account` with `WebhookSecret` = platform Connect webhook secret.

- [ ] **Step 1:** Tests: bad signature ⇒ 400; unknown `account` ⇒ 200, nothing written (Review Focus 2); `checkout.session.completed` for a known account marks the order paid (reuse the existing capture fixture); `account.application.deauthorized` ⇒ row `is_active=false` (Review Focus 3); Connect rows are skipped by per-store webhook provisioning in `settings.go`.
- [ ] **Step 2-4:** FAIL → implement → PASS. **Step 5:** Commit `feat(payments): route Stripe Connect webhooks to the store`.

### Task 7: Admin UI and callback

**Files:**
- Create: `apps/admin/app/payments/stripe/callback/route.ts` (canonical host: read `code`, `state`, `error`; call `complete` through the existing server API client with the session; redirect to `https://{slug}-admin.<base>/settings/payments?stripe=connected|failed`)
- Modify: `apps/admin/lib/auth/host-policy.ts` (`"/payments/stripe/callback"` in `CANONICAL_ALLOWED_PREFIXES`)
- Modify: `apps/admin/components/settings/ProviderCard.tsx`, `PaymentConfigForm.tsx`, `app/(admin)/settings/payments/actions.ts`, `lib/api/settings-api.ts`
- Test: `apps/admin/components/settings/StripeConnect.test.tsx`, `apps/admin/lib/auth/host-policy.test.ts`

- [ ] **Step 1:** Tests: not connected ⇒ a "Connect with Stripe" button (no key fields); Connect row ⇒ "Connected · Live" with the masked account id and "Disconnect"; key row ⇒ existing form plus "Switch to one-click connection"; `?stripe=failed` ⇒ "Stripe didn't connect. Try again, or contact us if it keeps failing."; `connect_unavailable` ⇒ the key form stays (so dev keeps working before Task 0). Host policy allows the callback path on the canonical host only.
- [ ] **Step 2-4:** FAIL → implement → PASS (`npm test -w @mark8ly/admin`, `tsc`). **Step 5:** Commit `feat(admin): connect Stripe in one click`.

### Task 8: Turn it on

- [ ] After Task 0 in development: set `stripeConnect.development = true`, deploy, connect a Stripe **test** account end to end (connect, pay with `4242…`, refund, disconnect in Stripe ⇒ deactivated), check MarketplaceAdmin/Storefront env bytes in the deploy log stay under 4,096.
- [ ] Then production: `stripeConnect.production = true`, promote, connect one real seller. Commit `feat(infra): enable Stripe Connect in <stage>`.
