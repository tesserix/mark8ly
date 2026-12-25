# Go-live sign-off plan (21 Dec 2026)

The owner runs the tests; Claude watches logs, Sentry and alarms live and fixes failures.
The detailed per-store checklist is `2026-12-21-dev-golive-test-plan.md`; this plan wraps it
with accounts, order, sign-off, wipe and launch.

Decisions so far (owner, 21 Dec):

- Launch = the next production promotion after this sign-off. Code freeze until then.
- After sign-off, wipe **test data** on dev and production. Production keeps running.
- Southeast Asia (Ninja Van) stays off for launch; tested and opened after launch.
- All merchants and users use `+tag` addresses on the owner's mailbox.
- Test keys go in `.golive-test-keys.env` at the repo root (local only, git-excluded,
  mode 600). Never live keys there. Claude never reads it.

## Phase 0 — Accounts and keys

| Integration | Store | Mode | Status |
|---|---|---|---|
| Stripe Connect (platform) | S1–S5 | test; "Skip this form" on Stripe's connect page makes a test account | ready |
| Razorpay | S6 India | test mode keys (`rzp_test_…`) | ready |
| Delhivery | S6 India | **live API only** (no sandbox): rates freely, create 1 shipment then cancel, no pickup | ready |
| Shippit | S1 Australia | staging account at `app.staging.shippit.com` | to create |
| ShipStation (API V2) | S2 US, plus S3–S5 | test key if offered | to create (check existing dev keys first) |
| Easyship | S3 UK | sandbox token (`sand_…`) | to create (check with Samyak first) |
| Razorpay live | production India sanity store | submit website for approval now (24–48 h) | owner |

## Phase 1 — Email tags

One tag per person per store, so every email can be traced: `<you>+<store>-<role>@…`

| Store | Owner | Staff | Customer |
|---|---|---|---|
| S1 Australia | `+au-owner` | `+au-staff` | `+au-buyer` |
| S2 United States | `+us-owner` | — | `+us-buyer` |
| S3 United Kingdom | `+uk-owner` | — | `+uk-buyer` |
| S4 Germany (EU) | `+de-owner` | — | `+de-buyer` |
| S5 New Zealand / Canada | `+nz-owner` | — | `+nz-buyer` |
| S6 India | `+in-owner` | `+in-staff` | `+in-buyer` |
| Production sanity | `+prod1-owner`, `+prod2-owner` | — | `+prod1-buyer` |

Integration accounts: `+shippit`, `+shipstation`, `+easyship`.

## Phase 2 — Test pass on dev

Run order (ready stores first, so keys can arrive meanwhile):

1. S6 India — Razorpay + Delhivery
2. S4 Germany, S5 NZ/Canada — Stripe + ShipStation
3. S1 Australia — Stripe + Shippit + ShipStation
4. S2 United States — Stripe + ShipStation + TaxJar
5. S3 United Kingdom — Stripe + Easyship + ShipStation
6. Section 3 of the test plan (once-only checks: email, in-store, team, merchant app, CLI)

How we work:

- Tell Claude "starting S6"; Claude tails API, worker and admin logs, Sentry and alarms for
  that store.
- Each failure: one line in chat (store, step, what you saw). Claude finds the cause and
  ships a fix PR; you re-test that step after the dev deploy.
- Merchant app: test with a `dev-apk` / `dev-testflight` build (these point at dev). The
  storefront app is bound to production; it is checked in Phase 6.

## Phase 3 — Countries decision

Rule (19 Dec): a country stays open only if its payment **and** shipping passed.

- Open today: AU, NZ, US, CA, GB, IE, DE, FR, IT, ES, NL, IN.
- Any country whose integration failed is switched off before launch.
- **Launch list (owner, 24 Dec): 15 countries** = the 12 above + Belgium, Hong Kong, Singapore (Stripe + Easyship discounted couriers, once S3 Easyship passes). The ~27 Stripe countries where Easyship needs the merchant's own courier open in a batch after launch.
- Broadening: Easyship can fulfil countries ShipStation does not. If S3 passes, Claude lists
  the countries Easyship plus Stripe cover; owner picks which to open; one change switches
  them on and each new country gets a short sign-up + checkout + rate check on dev.
- **Once-only platform checks** (run log section D: merchant app, Android App Link, close a
  store, customer data erasure, Sentry, CLI) run with this country-unlock step, after AU, US
  and UK sign-off (owner, 25 Dec). They are not part of any single store's sign-off.

## Phase 4 — Sign-off

- [ ] Every line in the test plan ticked or a fix verified
- [ ] No open Sentry errors from the pass; no alarms firing
- [ ] Final country list agreed
- [ ] Dev Slack notices switched off (`gh variable delete DEV_ASSISTED_NOTICES --env development`)
- [ ] Owner says "signed off"

## Phase 5 — Wipe and launch

Wiping cannot be undone. Claude lists the exact scope (tenants, stores, users, stored keys,
uploaded media, Stripe test objects) and takes a database snapshot first; the owner
confirms before anything is deleted.

1. Dev: snapshot, then wipe test tenants and their data.
2. Production: list any test data there (pre-launch stores, test users); snapshot; wipe
   after confirmation.
3. Launch promotion (owner approves in GitHub): `SENTRY.production` on, live save-offer
   coupon minted, Stripe live failed-payment setting set.
   Stripe Connect on production: owner changed the plan (25 Dec) to enable it right after the
   interim production promotion that carries the AU fixes, not at launch. Owner first puts the live
   `connect-secret-key`, `connect-client-id` and `connect-webhook-secret` (Connect webhook →
   `/connect-webhooks/stripe`) in production SSM under `/mark8ly/production/stripe/`, then a PR
   flips `STRIPE_CONNECT.production` to true in `infra/aws/sst.config.ts`, then promote.
   Without the three parameters the API does not start.
   Status 25 Dec: identity verified; integration choices confirmed (direct charges, Stripe-hosted
   OAuth, Stripe carries loss liability); redirect URI added; Connect webhook created (5 events);
   `connect-secret-key` (live, restricted "except sensitive") and `connect-webhook-secret` saved.
   Platform profile approved; `connect-client-id` (live `ca_`) saved. #1626 turns Connect on and
   #1625 turns Sentry on for production; both promoted to production 25 Dec (0b15e0d):
   Connect flag on in the admin server, Sentry test error from mark8ly.com received.
   Interim promotion of 67a5e54 (AU fixes F150–F183) to production done 25 Dec, Connect off.
4. Release 1: GitHub Release plus the welcome note.

## Phase 6 — Production sanity

Owner (25 Dec): the live sanity order (connect a real Stripe account, small live payment and
refund) runs last, after all countries are unlocked. Until then Connect is on in production but
unproven end to end with a live account.

1. Create 1–2 stores with `+prod` tags and **live** keys (India only once Razorpay live is
   approved).
2. One real low-value order per store: checkout, payment, shipping label, email, refund.
3. Storefront app build against one sanity store.
4. Owner confirms; then wipe the sanity stores (same snapshot + confirm rule), refund
   anything outstanding, and delete `.golive-test-keys.env`.
