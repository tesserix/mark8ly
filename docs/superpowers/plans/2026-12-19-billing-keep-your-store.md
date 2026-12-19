# Billing "Keep your store" Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the trial merchant's plan-change path with one "Keep your store" card that adds a card through Stripe Checkout, charges at trial end (or at once after expiry), and moves the store to `active` on the first paid invoice.

**Architecture:** A new `POST /subscription/keep-store` endpoint resolves the Studio price for the row's tier and currency and opens a Stripe Checkout session in subscription mode with `subscription_data.trial_end` set while the trial is running. Stores that already have a Stripe subscription get a Stripe billing-portal URL instead, so there is never a second subscription. The `checkout.session.completed` and `invoice.paid` webhooks mark the card on file and perform the trialing/expired/store_closed → active transitions. The admin Billing page renders one `KeepYourStoreCard` at the top.

**Tech Stack:** Go (gin, gorm, stripe-go via `internal/billing/stripe`), Next.js admin (React Query, Vitest), Postgres.

**Spec:** `docs/superpowers/specs/2026-12-19-billing-keep-your-store-design.md`

## Global Constraints

- The word "Pro" never appears in merchant-facing copy added or touched by this plan.
- No charge at card-add time while the trial is running; the first charge date is the trial end (`trial.EndsAt(row)`).
- Exactly one Stripe subscription per store. Never create a subscription for a row whose `stripe_subscription_id` is non-empty.
- Prices shown are the amounts of the Stripe prices that will be charged, resolved with `billingstripe.PriceIDFor(ctx, c, PlanStudio, period, currency, row.PriceTier)`; never a separate table.
- Webhooks own status transitions, through `statemachine.Transition`, with `Actor: "system:webhook:stripe"`.
- Copy (exact):
  - Heading: `Keep your store after your trial`
  - Trial line: `Your trial ends on {date}. Add a card to keep {storeName} running.`
  - Under button: `You won't be charged until {date}.`
  - Button: `Add card`
  - Expired line: `Your trial has ended. Add a card to reopen {storeName}.`
  - Footer: `Need more stores or a custom setup? Talk to us`
  - Summary: `Studio · {Monthly|Annual} · next payment {date} · {brand} ending {last4}`
- Backend tests: `cd services/marketplace-api && go test ./...` style per package; admin tests: `cd apps/admin && npx vitest run <path>`.
- Before each commit: `node --test scripts/credential-guard.test.mjs` and `git diff --cached | gitleaks stdin --redact`. Test fixtures use low-entropy fake ids (`cus_test_aaaa`, `sub_test_aaaa`, `price_test_aaaa`).

## Review Focus

1. Stripe sends a $0 `invoice.paid` when a trial subscription is created: it must NOT move a `trialing` store to `active` (only an invoice with `amount_paid > 0` does). Test in Task 4.
2. A replayed `invoice.paid` or `checkout.session.completed` must be a no-op, not an error (CAS conflict / invalid transition swallowed). Tests in Tasks 3 and 4.
3. A row that already has `stripe_subscription_id` must get a portal URL and never a second Checkout subscription; `checkout.session.completed` must not overwrite a different existing subscription id. Tests in Tasks 2 and 3.
4. A store whose trial already ended must not send a past `trial_end` to Stripe (Stripe rejects it); it charges now. Test in Task 2.
5. A legacy row with empty `billing_currency` must get a clear 409 `billing_currency_missing`, never a fallback USD charge. Test in Task 2.

---

### Task 1: Checkout session supports a trial end and requires a card

**Files:**
- Modify: `services/marketplace-api/internal/billing/stripe/checkout.go`
- Test: `services/marketplace-api/internal/billing/stripe/checkout_test.go`

**Interfaces:**
- Produces: `billingstripe.CheckoutInput` gains `TrialEnd int64` (unix seconds; 0 = no trial). `CreateCheckoutSession` sets `params.SubscriptionData.TrialEnd` when `TrialEnd > 0`, and always sets `params.PaymentMethodCollection = "always"`. Metadata gains `"keep_store": "1"` when `in.KeepStore` (new `KeepStore bool`) is true.

- [ ] **Step 1: Write the failing tests** `TestCreateCheckoutSession_TrialEndSetsSubscriptionTrialEnd` (TrialEnd 1893456000 → request form has `subscription_data[trial_end]=1893456000` and `payment_method_collection=always`) and `TestCreateCheckoutSession_NoTrialEndOmitsIt` (TrialEnd 0 → no `subscription_data[trial_end]`). Use the existing fake Stripe server pattern in `checkout_test.go`.
- [ ] **Step 2: Run** `go test ./internal/billing/stripe/ -run TestCreateCheckoutSession_` — Expected: FAIL (unknown field `TrialEnd`).
- [ ] **Step 3: Implement** the two fields and params in `checkout.go`.
- [ ] **Step 4: Run** the same command — Expected: PASS; then `go test ./internal/billing/stripe/` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(billing): checkout sessions can defer the first charge to a trial end`

### Task 2: `POST /subscription/keep-store` endpoint

**Files:**
- Create: `services/marketplace-api/internal/subscription/keepstore/keepstore.go`
- Create: `services/marketplace-api/internal/subscription/keepstore/keepstore_test.go`
- Create: `services/marketplace-api/internal/handlers/admin/subscription_keep_store.go`
- Create: `services/marketplace-api/internal/handlers/admin/subscription_keep_store_test.go`
- Modify: `services/marketplace-api/internal/handlers/admin/routes.go` (mount under the existing `sub` group, next to `sub.POST("/checkout", …)`, same authz as `/checkout`)
- Modify: `services/marketplace-api/cmd/marketplace-api/main.go` (wire it; delete `stripeClientAdapter.CreateCheckoutSession` and its two `TODO(P3)` comments if, after Task 6, nothing calls `/subscription/checkout`; otherwise leave the legacy endpoint untouched)

**Interfaces:**
- Consumes: Task 1's `billingstripe.CheckoutInput{TrialEnd, KeepStore}`; `subscription.Service.EnsureStripeCustomer`; `trial.EndsAt(row)`; `billingstripe.PriceIDFor`; `billingstripe.CreatePortalSession`.
- Produces:
  - `keepstore.Input{TenantID, StoreID uuid.UUID; Period subscription.SubscriptionPeriod; Email string; SuccessURL, CancelURL string; Now time.Time}`
  - `keepstore.Output{URL string; Kind string}` where `Kind` is `"checkout"` or `"portal"`
  - `func (s *Service) Start(ctx context.Context, in Input) (Output, error)`
  - Errors: `keepstore.ErrBillingCurrencyMissing` (handler → 409 `billing_currency_missing`), `keepstore.ErrNotEligible` (status `active`, `past_due`, `payment_action_required`, `pending_hard_delete`, `hard_deleted` → 409 `not_eligible`)
  - Handler: `POST /admin/stores/:storeId/subscription/keep-store` body `{"period":"monthly"|"annual"}` → `200 {"url": "...", "kind": "checkout"|"portal"}`. Success URL `/settings/billing?keep_store=done`, cancel URL `/settings/billing`, built from the existing admin base URL helper the portal handler uses.

- [ ] **Step 1: Write the failing service tests** in `keepstore_test.go` with fakes for the Stripe calls:
  - `TestStart_TrialingNoSubscription_OpensCheckoutWithTrialEnd`: row trialing, `EndsAt` = Now+30d, currency `aud`, tier developed → Checkout called once with `TrialEnd == EndsAt.Unix()`, `PriceID` from `PriceIDFor(studio, annual, "aud", developed)`, `KeepStore: true`; `Kind == "checkout"`.
  - `TestStart_TrialEnded_OpensCheckoutWithoutTrialEnd`: row expired → `TrialEnd == 0`.
  - `TestStart_ExistingSubscription_ReturnsPortal`: row has `StripeSubscriptionID = "sub_test_aaaa"` → Checkout never called, portal called, `Kind == "portal"`.
  - `TestStart_EmptyBillingCurrency_Errors`: → `ErrBillingCurrencyMissing`, no Stripe calls.
  - `TestStart_Active_NotEligible`: → `ErrNotEligible`.
  - `TestStart_EnsuresCustomerFirst`: row without customer → `EnsureStripeCustomer` called before `PriceIDFor`.
- [ ] **Step 2: Run** `go test ./internal/subscription/keepstore/` — Expected: FAIL (package missing).
- [ ] **Step 3: Implement** `keepstore.Service` with a narrow interface for the Stripe calls (same style as `trial.StripeAPI`). Order: load row → eligibility → `EnsureStripeCustomer` → existing subscription? portal : (currency check → `PriceIDFor` → Checkout).
- [ ] **Step 4: Run** — Expected: PASS.
- [ ] **Step 5: Write handler tests** in `subscription_keep_store_test.go`: valid body → 200 with `url`/`kind`; `period` other than monthly/annual → 400; `ErrBillingCurrencyMissing` → 409 code `billing_currency_missing`; `ErrNotEligible` → 409 `not_eligible`. Run — Expected: FAIL; implement handler; run — Expected: PASS.
- [ ] **Step 6: Wire** in `routes.go` and `main.go`; run `go build ./... && go vet ./internal/... ./cmd/...` — Expected: clean. Run `python3 scripts/cli-contract/generate.py` from the repo root if the CLI contract check flags the new DTO, and include the regenerated file.
- [ ] **Step 7: Commit** `feat(billing): keep-store endpoint opens a deferred-charge checkout or the portal`

### Task 3: `checkout.session.completed` records the card and protects existing subscriptions

**Files:**
- Modify: `services/marketplace-api/internal/billing/dispatch/handlers.go` (`handleCheckoutSessionCompleted`)
- Modify: `services/marketplace-api/internal/billing/dispatch/dispatcher.go` (give the dispatcher the Stripe client it needs for the default-payment-method call, via a narrow interface `CustomerDefaulter{ SetDefaultPaymentMethodFromSubscription(ctx, customerID, subscriptionID string) error }`)
- Modify: `services/marketplace-api/internal/billing/stripe/` (add the implementation: read the subscription's `default_payment_method`, set it as the customer's `invoice_settings.default_payment_method`)
- Test: `services/marketplace-api/internal/billing/dispatch/handlers_checkout_keep_store_test.go`

**Interfaces:**
- Consumes: session metadata `keep_store=1` from Task 1.
- Produces: after a keep-store session completes, the row has `stripe_subscription_id` = the session's subscription and `has_default_payment_method = true`.

- [ ] **Step 1: Write the failing tests** (DB-backed, same harness as `handlers_customer_updated_test.go`):
  - `TestCheckoutCompleted_KeepStore_SetsSubscriptionAndCardOnFile`: row trialing, empty subscription id → after event: subscription id set, `has_default_payment_method` true, status still `trialing`, defaulter called once.
  - `TestCheckoutCompleted_DoesNotOverwriteDifferentSubscription`: row has `sub_test_old`, event carries `sub_test_new` → returns nil, row keeps `sub_test_old`, an error is logged.
  - `TestCheckoutCompleted_Replay_IsNoOp`: same event twice → second call returns nil and changes nothing.
  - Existing signup→trialing behaviour still passes (`go test ./internal/billing/dispatch/`).
- [ ] **Step 2: Run** `go test ./internal/billing/dispatch/ -run TestCheckoutCompleted_` — Expected: FAIL.
- [ ] **Step 3: Implement**: the UPDATE sets `stripe_subscription_id` only `WHERE stripe_subscription_id IS NULL OR stripe_subscription_id = '' OR stripe_subscription_id = ?`; when `keep_store=1`, set `has_default_payment_method = true` and call the defaulter (failure is logged, not returned, so the webhook is not retried forever).
- [ ] **Step 4: Run** the package tests — Expected: PASS.
- [ ] **Step 5: Commit** `feat(billing): checkout completion records the card without replacing a subscription`

### Task 4: `invoice.paid` reopens and activates stores

**Files:**
- Modify: `services/marketplace-api/internal/billing/dispatch/handlers.go` (`handleInvoicePaid`)
- Test: `services/marketplace-api/internal/billing/dispatch/handlers_invoice_paid_activate_test.go`

**Interfaces:**
- Produces: `invoice.paid` with `amount_paid > 0` moves a row in `trialing`, `expired` or `store_closed` to `active` via `statemachine.Transition` (`Reason: "invoice.paid"`). All other statuses unchanged by this step.

- [ ] **Step 1: Write the failing tests**:
  - `TestInvoicePaid_ZeroAmount_TrialingStaysTrialing` (amount_paid 0).
  - `TestInvoicePaid_TrialingBecomesActive` (amount_paid 2900).
  - `TestInvoicePaid_ExpiredBecomesActive` and `TestInvoicePaid_StoreClosedBecomesActive`; assert `readonly` no longer applies (`statemachine.IsReadOnly(row.Status) == false`).
  - `TestInvoicePaid_Replay_IsNoOp` (second identical event on an `active` row → nil, still active).
- [ ] **Step 2: Run** `go test ./internal/billing/dispatch/ -run TestInvoicePaid_` — Expected: FAIL.
- [ ] **Step 3: Implement** after the existing first_charge update: parse `amount_paid`; if > 0 and status in {trialing, expired, store_closed}, `Transition` to active; swallow `ErrCASConflict` / `ErrInvalidTransition` as the checkout handler does. Keep the existing `sendTrialBilled` behaviour.
- [ ] **Step 4: Run** `go test ./internal/billing/dispatch/ ./internal/subscription/...` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(billing): first paid invoice activates trial, expired and closed stores`

### Task 5: Studio prices on the subscription response

**Files:**
- Modify: `services/marketplace-api/internal/handlers/admin/subscription.go` (response struct + `GetSubscription`)
- Test: `services/marketplace-api/internal/handlers/admin/subscription_keep_store_prices_test.go`

**Interfaces:**
- Produces: response field `keep_store_prices` (omitted when the row has no `billing_currency` or the lookup fails):
  `{"currency":"aud","monthly_minor":2900,"annual_minor":29000}` — amounts read from the Stripe prices `PriceIDFor` resolves for studio monthly/annual, in the row's currency (use the price's `currency_options` entry when the currency is not the price's base currency).
- Admin schema (Task 6) consumes `keepStorePrices: {currency: string, monthlyMinor: number, annualMinor: number} | null`.

- [ ] **Step 1: Write the failing test**: fake price lookup returns monthly 2900 / annual 29000 aud → response has those values; empty `billing_currency` → field absent; lookup error → field absent and request still 200.
- [ ] **Step 2: Run** — Expected: FAIL. **Step 3: Implement** with a short-lived in-process cache keyed by (tier, currency) so the Billing page does not call Stripe on every load. **Step 4: Run** — Expected: PASS.
- [ ] **Step 5: Commit** `feat(billing): subscription response carries the Studio prices it will charge`

### Task 6: `KeepYourStoreCard` on the Billing page

**Files:**
- Create: `apps/admin/app/(admin)/settings/billing/KeepYourStoreCard.tsx`
- Create: `apps/admin/tests/unit/app/settings/billing/KeepYourStoreCard.test.tsx`
- Modify: `apps/admin/lib/api/subscription/schemas/billing.ts` (parse `keep_store_prices`)
- Modify: `apps/admin/lib/api/subscription/billing.ts` (add `startKeepStore(storeId: string, period: 'monthly' | 'annual'): Promise<{ url: string; kind: 'checkout' | 'portal' }>`)
- Modify: `apps/admin/lib/api/subscription/hooks/useBilling.ts` (add `useStartKeepStore(storeId)` mutation; on success `window.location.assign(url)`)
- Modify: `apps/admin/lib/copy/subscription.ts` (the Global Constraints copy, under `subscriptionCopy.keepStore`)
- Modify: `apps/admin/app/(admin)/settings/billing/BillingClient.tsx` (render the card first; on `?keep_store=done` invalidate the plan query and toast "Card added")
- Modify: `apps/admin/app/(admin)/settings/billing/PlanCard.tsx` (remove the trial-path link to `/settings/billing/plan-change`; keep period switching for card-on-file stores)
- Modify: `apps/admin/lib/api/settings-tier2-api.ts` (remove `createCheckoutSession` if unused after this task)

**Interfaces:**
- Consumes: Task 5's `keepStorePrices`, existing `CurrentPlan` fields (`status`, `trialEndsAt`, `hasDefaultPaymentMethod`, `paymentMethodBrand`, `paymentMethodLast4`, `periodEnd`), Task 2's endpoint.
- Produces: `export function KeepYourStoreCard({ plan, storeId, storeName }: { plan: CurrentPlan; storeId: string; storeName: string })`.

States (by `status` and `hasDefaultPaymentMethod`):
- trialing, no card → trial copy, Monthly/Annual toggle (default Annual), prices formatted with `Intl.NumberFormat` in `keepStorePrices.currency`, annual saving = `monthlyMinor*12 - annualMinor` shown on the Annual option, `Add card`, "won't be charged until".
- expired / store_closed → expired copy, toggle, `Add card` (no "won't be charged" line).
- card on file (trialing or active) → summary line; links "Switch to annual"/"Switch to monthly" (existing plan-change route), "Change card" (existing `openPortal`), "Cancel" (`/settings/billing/cancel`).
- `keepStorePrices` null → toggle hidden, button still works.
- Footer link always: "Need more stores or a custom setup? Talk to us" → `/settings/billing/pro-contact`.

- [ ] **Step 1: Write the failing tests**: one per state above asserting the exact copy, the toggle switching the shown price, the saving text, `Add card` calling `startKeepStore(storeId, 'annual')` by default, and no rendered text containing "Pro".
- [ ] **Step 2: Run** `cd apps/admin && npx vitest run tests/unit/app/settings/billing/KeepYourStoreCard.test.tsx` — Expected: FAIL.
- [ ] **Step 3: Implement** the card, API function, hook, schema and copy; render it in `BillingClient`.
- [ ] **Step 4: Run** the test, then `npx vitest run tests/unit/app/settings/billing` and `npx tsc --noEmit -p .` — Expected: PASS / clean.
- [ ] **Step 5: Commit** `feat(admin): Keep your store card replaces the trial plan picker`

### Task 7: Trial banner and reminder links

**Files:**
- Create: `apps/admin/components/billing/TrialEndingBanner.tsx` and its test under `apps/admin/tests/unit/components/billing/`
- Modify: the admin shell layout that renders page chrome (place the banner in the existing top notice slot, if one exists; otherwise directly above page content)
- Modify (only if the link is not already `/settings/billing`): the `TemplateTrialNoPMT*` bodies in `services/marketplace-api/internal/email/templates_content.go`

**Interfaces:**
- Consumes: `CurrentPlan.status`, `daysRemainingInTrial`, `hasDefaultPaymentMethod`.
- Produces: banner shown when `status === 'trialing' && !hasDefaultPaymentMethod && daysRemainingInTrial !== null && daysRemainingInTrial <= 14`; text `Your trial ends in {n} days. Add a card to keep your store.` linking to `/settings/billing`; dismiss stored in `sessionStorage` key `m8_trial_banner_dismissed`.

- [ ] **Step 1: Write failing tests**: shows at 14 days, hidden at 15, hidden with a card, hidden after dismiss in the same session.
- [ ] **Step 2: Run** — Expected: FAIL. **Step 3: Implement** and mount. **Step 4: Run** the test and `npx tsc --noEmit -p .` — Expected: PASS.
- [ ] **Step 5:** Check the five reminder templates' CTA link; if any points elsewhere, change it to the billing settings URL and run `go test ./internal/email/` — Expected: PASS.
- [ ] **Step 6: Commit** `feat(admin): trial-ending banner points at Keep your store`

### Task 8: Dev verification

- [ ] **Step 1:** Merge after CI is green; wait for the dev deploy.
- [ ] **Step 2:** On a trialing dev store with no card, use the card with Stripe test card `4242 4242 4242 4242`; confirm in the Stripe test dashboard that the subscription has `trial_end` = the store's trial end and the first invoice is $0.
- [ ] **Step 3:** Confirm the card shows the summary state and the banner is gone.
- [ ] **Step 4:** Use Stripe test clocks (or an expired dev store) to confirm a paid invoice moves the store to `active` and lifts read-only.
- [ ] **Step 5:** Record results in the PR description.
