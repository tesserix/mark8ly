# Billing: "Keep your store" instead of a plan screen

Date: 19 December 2026. Status: approved in chat, defaults marked below.

## Why

Mark8ly sells one public plan, Studio. A merchant at the end of a trial is
deciding whether to keep paying, not which plan to pick, so a plan-picker
screen adds a step and asks a question nobody has. The current path sends a
trial merchant through `/settings/billing/plan-change`, which runs the
plan-change orchestrator and, until #1422, failed with "Couldn't change plan"
for every trial store.

Success: a trial merchant can add a card in under a minute from the Billing
page, knows they won't be charged until the trial ends, and never meets the
plan-change step on that path.

## Goals

- One card at the top of Settings → Billing that covers the whole trial-to-paid
  decision: price, monthly or annual, add a card, when the first charge lands.
- Adding a card during the trial starts the Studio subscription with its first
  charge on the trial end date. Nothing is charged at the time of adding.
- After a card is on file, the same card shows the current state and the few
  actions a paying merchant needs.
- The trial-ending reminders point at this card.

## Non-goals

- A plan comparison or plan-picker screen.
- Paying early to end the trial (default, see below).
- Changing prices, trial length, read-only behaviour or the dunning flow.
- The shopper storefront or the mobile app.

## Anti-goals

- No second plan name shown to merchants. The word "Pro" does not appear;
  bigger needs are a "Talk to us" link.
- No charge at card-add time during a trial, and no copy that leaves the
  merchant unsure about that.
- No new path into the plan-change orchestrator for trial stores.

## What the merchant sees

### During the trial, no card on file

Top of Settings → Billing, above the existing cards:

- Heading: "Keep your store after your trial"
- Line: "Your trial ends on {date}. Add a card to keep {store name} running."
- Monthly / Annual toggle, with both Studio prices in the store's billing
  currency and the annual saving shown on the Annual option.
- Primary button: "Add card".
- Under the button: "You won't be charged until {date}."
- Footer link: "Need more stores or a custom setup? Talk to us" → the existing
  contact page (`/settings/billing/pro-contact` today; rename the route if
  convenient, the merchant never sees the word "Pro").

"Add card" opens Stripe's hosted page (Stripe Checkout). On success the
merchant returns to Billing and sees the next state. On cancel they return to
the same card, unchanged.

### Card on file (trialing or active)

The same card becomes a summary:

- "Studio · {Monthly|Annual} · next payment {date} · {brand} ending {last4}"
- During a trial, the next payment date is the trial end.
- Links: "Switch to annual" or "Switch to monthly", "Change card" (existing
  Stripe portal), "Cancel" (existing cancel page).

Switching period keeps using the existing plan-change path (fixed in #1422),
shown as a short confirmation, not a plan screen.

### Trial ended without a card

The store is read-only, as today. The same card is shown with "Your trial has
ended. Add a card to reopen {store name}." Adding a card here charges
immediately, since there is no trial left to defer to.

### Reminders

- The existing trial reminder emails (`TemplateTrialNoPMT15/10/7/3/1`) link to
  Settings → Billing.
- A slim banner across the admin in the last 14 days of the trial, only while
  no card is on file, linking to the card. Dismissible for the session.

## Constraints and facts the build relies on

- Stripe Checkout already exists: `POST /subscription/checkout` →
  `billingstripe.CreateCheckoutSession`, `Mode: "subscription"`. It does not
  set a trial end today, so as written it would charge at once.
- A deferred-charge path already exists: `POST /billing/subscription` →
  `trial.Subscriber.Subscribe`, which creates the Stripe subscription with
  `TrialEnd` = the store's effective trial end. It does not collect a card.
- `GET` subscription already returns `trial_ends_at`,
  `days_remaining_in_trial` and `has_default_payment_method`
  (`apps/admin/lib/api/subscription/schemas/billing.ts`).
- Stores created at signup have no Stripe customer (#827);
  `EnsureStripeCustomer` creates one and must run before any Stripe call.
- Billing writes are gated by `RequireBillingWrites`; production has them on.

## Settled after the builder check

1. **Status transitions are in scope.** The state machine allows
   trialing→active, expired→active and store_closed→active, but no handler
   performs them (the only `checkout.session.completed` handling is
   signup→trialing, `internal/billing/dispatch/handlers.go`). Build them:
   - Card added during the trial: the store stays `trialing`. It becomes
     `active` on the first paid invoice at trial end (`invoice.paid`).
   - Card added after expiry, or to a `store_closed` store: charged at once;
     `invoice.paid` moves it to `active` and lifts read-only. Both show the
     "reopen" variant of the card.
   - Without this, the reopen state takes payment and leaves the store
     read-only, so it ships with the card, not after it.
2. **One Stripe subscription per store, enforced.** Before creating anything,
   check the row's `stripe_subscription_id`. If one exists (for example from a
   card-less `POST /billing/subscription`), send the merchant to the Stripe
   billing portal to add the card to that customer (the subscription bills the
   customer's default card) rather than creating a second subscription. The checkout webhook must not overwrite a
   different existing subscription id. Dev has no such rows today (checked 19
   Dec); production is checked read-only before release, and any found are
   handled by the attach path, not a cleanup script.
3. **Price and currency come from the row, same as `trial.Subscribe`.** Use
   the row's `PriceTier` (so PPP stores see and pay PPP prices) and resolve
   the monthly and annual price ids the same way the trial flow does. The card
   displays exactly the amounts of the price ids it will charge, read from
   that resolution, never from a separate table. The currency is the store's
   currency at signup if `billing_currency` is empty; once set it is locked,
   as today. Remove the checkout adapter's empty-`PriceID` TODO in
   `cmd/marketplace-api/main.go` as part of this.
4. **"Card on file" stays `has_default_payment_method`, kept correct.** The
   flag only changed on `customer.updated`, so a Checkout card would never set
   it. The checkout success handler now sets the card as the customer's
   default and sets the flag, so the card's states, the banner and the no-card
   reminder emails all read the one existing flag.

## Left to the builder

- How the card is collected with the charge deferred. The likely shape is a
  Checkout session in subscription mode with
  `subscription_data.trial_end` set to the store's trial end and card
  collection required, reusing the existing checkout endpoint with a trial
  option. A Checkout session in setup mode followed by `trial.Subscribe` also
  works. Pick one; either way there is one Stripe subscription per store and
  the webhook stays the owner of status transitions.
- Where the two prices come from on the client (the same source the current
  PlanCard uses).
- Whether the banner is a new component or an existing notice slot.
- Tests: the card's three states, the toggle, the "won't be charged until"
  copy, and a backend test that the trial-period checkout sets the trial end
  and never charges at creation.

## Decisions marked as my call (defaults; the user can override)

1. Annual pricing: use the annual Studio prices already in the price catalog;
   no new discount.
2. No "pay now and end the trial early" option.
3. "Pro" is not named anywhere; the card ends with "Need more stores or a
   custom setup? Talk to us". (Confirmed by the user on 19 Dec.)
4. Banner shows in the last 14 days of the trial.
