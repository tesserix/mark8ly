# Razorpay guided setup Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** An Indian seller can open a Razorpay account by following an in-admin guide, paste two keys that Mark8ly checks on the spot, and set up the webhook from exact instructions; the shared payment settings stop losing secrets.

**Architecture:** Server-side key format checks and a live read-only Razorpay call run inside the existing `PUT /settings/payments/:provider` handler before anything is stored, and in the existing (placeholder) `POST /settings/payments/:provider/test`. The admin Razorpay card becomes a numbered guide above the existing key form. Three bugs in the shared handler and checklist are fixed first because every later task saves through them.

**Tech Stack:** Go (gin, gorm, hand-rolled `net/http` Razorpay client in `internal/payment/razorpay.go`), Next.js admin (`apps/admin`, vitest + Testing Library).

**Spec:** `docs/superpowers/specs/2026-12-14-payments-design.md` (section "Razorpay: guided sign-up, keys checked on the spot"). Plan B, Stripe one-click, is `docs/superpowers/plans/2026-12-15-stripe-connect.md`.

## Global Constraints

- Seller keys are stored encrypted through `internal/carriersecrets` (AGENTS.md); never logged, never returned in full (existing `****1234` masking stays).
- No Mark8ly Razorpay account, no partner OAuth (spec: "Later, not now").
- Mark8ly takes no cut of sales; nothing here touches amounts.
- PAN, bank and identity documents never pass through Mark8ly; the guide links out to razorpay.com.
- Copy: plain words, short sentences; error messages say what to do next.
- Razorpay key id format: `^rzp_(live|test)_[A-Za-z0-9]{14}$`; key secret: `^[A-Za-z0-9]{24}$`.
- The key's mode comes from its prefix: `rzp_live_` ⇒ `live`, `rzp_test_` ⇒ `test`; a request whose `mode` disagrees is rejected.
- Live check: `GET https://api.razorpay.com/v1/payments?count=1` with HTTP basic auth `key_id:key_secret`, 5 s timeout. 200 ⇒ valid; 401 ⇒ wrong keys; anything else or a network error ⇒ "could not reach Razorpay", key not saved.
- Webhook URL shown to the seller: `{MARKETPLACE_PUBLIC_API_BASE_URL}/api/v1/webhooks/{storeSlug}/razorpay`; events to tick: `payment.captured`, `payment.failed`, `refund.created`.

## Rulings (decisions this plan makes where the spec cannot be met as written)

- Spec says "a working key shows Connected with the account's name". Razorpay's key API exposes no merchant name; the card shows "Connected · Live" or "Connected · Test" instead.
- Spec says "webhooks are set up for the seller where Razorpay's API allows it". Razorpay's webhook API is partner-only, so the guide shows the URL, the three events and where to paste the secret. `webhook_events` has no store column, so there is no "Check webhook" button; nothing is lost because a missing webhook still leaves the existing payment-verify path (`storefront/payment_verify.go`) confirming orders.
- Screenshots in the guide are left out: none exist and Razorpay's dashboard changes; each step names the exact menu path. The how-to video is recorded after ship (spec).

## Review Focus

1. A seller re-saving Razorpay with only "Active" toggled (secret field left blank) must keep the stored secret — pinned in Task 1.
2. Pasting a key with surrounding spaces or a trailing newline (copy from Razorpay) must be trimmed, not rejected — pinned in Task 2.
3. Razorpay down or slow must not store an unchecked key and must say so plainly — pinned in Task 3.
4. A test key saved with mode "live" must be refused, so live checkout never runs on test keys — pinned in Task 2.
5. A seller with only an inactive gateway must not see "Set up a payment gateway" ticked — pinned in Task 1.

---

### Task 1: Stop losing secrets; checklist counts active gateways only

**Files:**
- Modify: `services/marketplace-api/internal/handlers/admin/settings.go` (Upsert update branch ~:400-415; Delete ~:565-626)
- Modify: `services/marketplace-api/internal/handlers/admin/setupprogress.go:71-72`
- Test: `services/marketplace-api/internal/handlers/admin/settings_secretstore_test.go`, `services/marketplace-api/internal/handlers/admin/setupprogress_test.go`

**Interfaces:**
- Produces: on update, `secret_key_encrypted` is written only when the request's `secret_key` is non-empty; Delete destroys `webhook_secret_encrypted` too; `has_payment_provider` = EXISTS row with `is_active = true`.

- [ ] **Step 1: Write the failing tests**
  - `TestPaymentUpsert_BlankSecretKeepsStoredSecret`: create a razorpay row via Upsert with `secret_key: "abc..."`, then Upsert again with `secret_key: ""`; assert the stored `secret_key_encrypted` is unchanged.
  - `TestPaymentDelete_DestroysWebhookSecret`: Upsert with `webhook_secret`, Delete; assert the fake secret store's `Destroy` was called for the webhook-secret reference.
  - `TestSetupProgress_InactiveGatewayDoesNotCount`: one row with `is_active=false` ⇒ `has_payment_provider` false; flip to true ⇒ true.
- [ ] **Step 2: Run** `go test ./internal/handlers/admin/ -run 'BlankSecretKeeps|DestroysWebhookSecret|InactiveGatewayDoesNotCount'` — Expected: 3 FAIL.
- [ ] **Step 3: Implement** — in the update branch add `secret_key_encrypted` to `updates` only when `req.SecretKey != ""`; in Delete destroy the webhook-secret reference alongside the other two (same nil-safe pattern); in setupprogress add `AND is_active` to the EXISTS.
- [ ] **Step 4: Run** the package tests — Expected: PASS.
- [ ] **Step 5: Commit** `fix(payments): keep stored secrets on partial saves; checklist counts active gateways`.

### Task 2: Razorpay key format and mode checks at the API

**Files:**
- Create: `services/marketplace-api/internal/payment/razorpay_keys.go`
- Test: `services/marketplace-api/internal/payment/razorpay_keys_test.go`
- Modify: `services/marketplace-api/internal/handlers/admin/settings.go` (Upsert, after the country check)

**Interfaces:**
- Produces: `func ValidateRazorpayKeys(keyID, keySecret, mode string) (normalizedID, normalizedSecret string, err error)` in package `payment`; `err` is a `*KeyError{Field string; Message string}` whose `Message` is seller-facing copy.

- [ ] **Step 1: Write the failing test** — table test `TestValidateRazorpayKeys`:
  - `"  rzp_live_AbCdEf12345678\n"`, 24-char secret, `live` ⇒ ok, trimmed values.
  - `rzp_test_…`, mode `live` ⇒ `Field "mode"`, message `"This is a test key. Switch to Test mode, or paste your Live keys."`.
  - `pk_live_…` or `sk_live_…` ⇒ `Field "api_key"`, message `"That looks like a Stripe key. Paste the Razorpay Key ID; it starts with rzp_live_ or rzp_test_."`.
  - secret of 23 chars ⇒ `Field "secret_key"`, message `"The Key Secret is 24 letters and numbers. Copy it again from Razorpay."`.
  - Key ID pasted into the secret (starts `rzp_`) ⇒ `Field "secret_key"`, message `"That is the Key ID. Paste the Key Secret in this box."`.
- [ ] **Step 2: Run** `go test ./internal/payment/ -run TestValidateRazorpayKeys` — Expected: FAIL (undefined).
- [ ] **Step 3: Implement** `ValidateRazorpayKeys` with the Global Constraints regexes after `strings.TrimSpace`. In Upsert, when `provider == "razorpay"` and `req.SecretKey != ""` (a blank secret on update keeps the stored one, Task 1), call it, replace `req.APIKey/req.SecretKey` with the normalized values, and on error return 400 `{"error":"invalid_key","field":…,"message":…}`.
- [ ] **Step 4: Add handler test** `TestPaymentUpsert_RazorpayRejectsTestKeyInLiveMode` asserting 400, `field: "mode"`, and that no row was written. Run the admin package — Expected: PASS.
- [ ] **Step 5: Commit** `feat(payments): check Razorpay key format and mode before saving`.

### Task 3: Live Razorpay key check on save and on "Test connection"

**Files:**
- Modify: `services/marketplace-api/internal/payment/razorpay.go` (add method)
- Test: `services/marketplace-api/internal/payment/razorpay_test.go`
- Modify: `services/marketplace-api/internal/handlers/admin/settings.go` (Upsert; replace the placeholder body of `TestConnection` for razorpay)

**Interfaces:**
- Consumes: `ValidateRazorpayKeys` (Task 2).
- Produces: `func (g *RazorpayGateway) CheckKeys(ctx context.Context) error` returning `ErrKeysRejected` (401) or `ErrProviderUnavailable` (other status / network / timeout); the handler maps them to `{"error":"keys_rejected"}` 400 and `{"error":"provider_unavailable"}` 502.
- Produces: `PaymentSettingsHandler` gains an injectable `razorpayBaseURL string` (default `https://api.razorpay.com`) for tests; follow how `RazorpayGateway` already takes its base URL in `razorpay_test.go`.

- [ ] **Step 1: Write the failing tests** with `httptest.Server`:
  - `TestRazorpayCheckKeys_OK`: server asserts `GET /v1/payments?count=1` and basic auth `rzp_test_…:secret`; returns 200 ⇒ nil.
  - `TestRazorpayCheckKeys_Rejected`: 401 ⇒ `errors.Is(err, ErrKeysRejected)`.
  - `TestRazorpayCheckKeys_Unavailable`: 503, and a handler that sleeps past a 50 ms test timeout ⇒ `ErrProviderUnavailable`.
  - Handler: `TestPaymentUpsert_RazorpayRejectedKeysNotStored` (401 ⇒ 400 `keys_rejected`, no row); `TestPaymentUpsert_RazorpayUnavailableNotStored` (503 ⇒ 502 `provider_unavailable`, no row, message `"We couldn't reach Razorpay to check your keys. Nothing was saved. Try again in a minute."`); `TestPaymentTestConnection_RazorpayCallsProvider` (stored keys, 200 ⇒ `success: true`; 401 ⇒ `success:false, error:"Razorpay rejected these keys. Generate new keys in Razorpay and save them here."`).
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement** `CheckKeys` (5 s timeout per Global Constraints, never log the secret); in Upsert call it after Task 2's validation and before any `Put`; in `TestConnection` resolve the stored keys the way checkout does (`resolveCred` pattern) and call it. Other providers keep today's behaviour.
- [ ] **Step 4: Run** `go test ./internal/payment/ ./internal/handlers/admin/` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(payments): check Razorpay keys with Razorpay before saving`.

### Task 4: Admin guide, labelled fields and inline checks for Razorpay

**Files:**
- Create: `apps/admin/components/settings/RazorpayGuide.tsx`
- Create: `apps/admin/lib/settings/razorpay-keys.ts` (client-side mirror of Task 2's rules for instant feedback)
- Modify: `apps/admin/components/settings/PaymentConfigForm.tsx` (razorpay branch: labels, inline messages, show server `message` for `invalid_key` / `keys_rejected` / `provider_unavailable`)
- Modify: `apps/admin/components/settings/ProviderCard.tsx` (render `RazorpayGuide` above the form while not connected; "Connected · Live/Test" when active)
- Test: `apps/admin/components/settings/RazorpayGuide.test.tsx`, `apps/admin/lib/settings/razorpay-keys.test.ts`

**Interfaces:**
- Consumes: the API error shape from Tasks 2-3 (`error`, `field`, `message`).
- Produces: `checkRazorpayKeyId(value: string, mode: "test"|"live"): string | null` and `checkRazorpayKeySecret(value: string): string | null` (null = fine) using the exact messages from Task 2; `<RazorpayGuide webhookUrl={string} />`.

- [ ] **Step 1: Write the failing tests**
  - `razorpay-keys.test.ts`: same cases and messages as Task 2's table.
  - `RazorpayGuide.test.tsx`: renders five numbered steps with these headings — "Create your Razorpay account", "Finish KYC in Razorpay", "Switch to Live mode", "Generate API keys", "Add the webhook"; the first links to `https://razorpay.com/` with `target="_blank"` and `rel="noopener noreferrer"`; step 5 shows the passed `webhookUrl`, a copy button, and the three event names.
  - `PaymentConfigForm` test: typing `rzp_test_…` while mode is Live shows the mode message under the Key ID field before submit; a server `keys_rejected` response shows its `message` under the form.
- [ ] **Step 2: Run** `npx vitest run --root apps/admin components/settings/RazorpayGuide.test.tsx lib/settings/razorpay-keys.test.ts` — Expected: FAIL.
- [ ] **Step 3: Implement.** Step bodies (copy fixed by this plan):
  1. "Create your Razorpay account" — "Sign up at razorpay.com with your business email. You'll need your PAN and a bank account. These go to Razorpay, not to us."
  2. "Finish KYC in Razorpay" — "Razorpay checks your documents, usually within a few days. You can take test payments while you wait."
  3. "Switch to Live mode" — "In the Razorpay dashboard, use the Test/Live switch at the top. Live mode appears once KYC is approved."
  4. "Generate API keys" — "Go to Account & Settings → API Keys → Generate Key. Copy the Key ID and Key Secret into the boxes below. Razorpay shows the secret only once."
  5. "Add the webhook" — "In Razorpay, go to Account & Settings → Webhooks → Add New Webhook. Paste this URL, choose a secret, tick these events, then paste the same secret below." The webhook URL is built in `page.tsx` from `NEXT_PUBLIC_*`/server config the page already reads for the API base, plus the store slug; if no base is available, build it from `https://api.${base}` the way the server's `MARKETPLACE_PUBLIC_API_BASE_URL` is set in `infra/aws/sst.config.ts`.
  Field labels: "Key ID" (placeholder `rzp_live_…`), "Key Secret". Keep the existing `<WatchHowLink placement="payments" />` on the page.
- [ ] **Step 4: Run** the admin suite `npm test -w @mark8ly/admin` and `npx tsc --noEmit -p apps/admin` — Expected: PASS, clean.
- [ ] **Step 5: Commit** `feat(admin): guided Razorpay setup with key checks`.

### Task 5: Docs and help copy

**Files:**
- Modify: `apps/onboarding/app/help/page.tsx` (the payments answer, if it describes pasting Razorpay keys) and `apps/onboarding/app/sitemap.ts` date for `/help` if changed.
- Modify: `apps/onboarding/app/guides/guides.ts` (`accept-upi-payments-online`: one paragraph pointing to the in-admin guide; bump its `updated`).

- [ ] **Step 1:** Update copy to match Task 4's steps (no claims of one-click for Razorpay).
- [ ] **Step 2: Run** `npm test -w @mark8ly/onboarding` — Expected: PASS (sitemap-freshness included).
- [ ] **Step 3: Commit** `docs(onboarding): Razorpay setup matches the in-admin guide`.
