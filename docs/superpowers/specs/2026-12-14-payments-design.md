# Payments: one-click connection and more ways to pay — design

Date: 2026-12-14
Status: draft, awaiting owner approval
Decisions: the owner handed every decision to the builder ("u decide"), so
everything below is the builder's call unless marked otherwise.
Build order: after the how-to videos, the FAQ fix and the app submission.

## Why

No owner has reached the payments step yet, and the step as built would stop
most of them: Settings → Payments asks for a Stripe secret key (`sk_…`) and
warns them not to paste the publishable one. Razorpay is the same. The owner
asked for two things: connect Stripe and Razorpay without typing keys, and
consider more payment options such as Cashfree.

Today the storefront knows Stripe (cards only), Razorpay (card, UPI,
netbanking) and PayPal (switched off in migration 000121). Online checkout
has no cash on delivery; the in-store till does take cash.

## Goals

1. An owner connects Stripe or Razorpay by signing in to that provider and
   approving, with no keys typed or seen.
2. Buyers see the ways they actually like to pay in each market, without the
   owner configuring each one.
3. Indian sellers can offer cash on delivery.

## Non-goals

- Cashfree, PayU, PhonePe PG or a second Indian gateway, for now. See
  "Not now".
- PayPal. It stays off.
- Manual "pay to my UPI ID or bank account" checkout. See "Not now".
- Changing Mark8ly's own subscription billing.

## Anti-goals

- Mark8ly ever holding a seller's secret key once one-click connection
  exists. Keys already stored stay in SSM (AGENTS.md) until the seller
  reconnects; nothing new is stored in plain text anywhere.
- A provider list so long that each one is half-tested. Every provider we
  list is tested end to end: checkout, webhook, refund, payout reporting.
- Mark8ly taking a cut of sales. The pricing promise is "no platform fee on
  sales"; a platform account must not add an application fee.

## The line-up

| Market | Provider | How the seller connects | What buyers get |
| --- | --- | --- | --- |
| Australia and everywhere else | Stripe | One click (Stripe Connect) | Cards, Apple Pay, Google Pay, and local methods Stripe offers in that country, such as Afterpay in Australia |
| India | Razorpay | One click once Mark8ly is an approved Razorpay partner; the key form until then | Cards, UPI, netbanking, wallets |
| India | Cash on delivery | A switch in Settings → Payments | Pay the courier in cash |

### Stripe: one click, and more than cards

- "Connect with Stripe" sends the seller to Stripe to sign in or create an
  account, then back connected. The seller owns the Stripe account; Mark8ly is
  the platform it is connected to. No application fee.
- Checkout uses Stripe's automatic payment methods instead of `card` only, so
  wallets and local methods appear where Stripe supports them for that
  seller's country and the buyer's device. The seller turns individual
  methods on or off in their own Stripe dashboard, not in Mark8ly.
- Sellers already connected with a key keep working. Settings shows
  "Switch to one-click connection" and, after they switch, Mark8ly deletes
  the stored key.

### Razorpay: one click after partner approval

- Mark8ly applies to Razorpay's partner programme for the account-connection
  flow. Until approval, the key form stays, rewritten with a short "where to
  find these" guide and a how-to video.
- After approval, "Connect with Razorpay" works like Stripe's, and stored keys
  are deleted after a seller switches.
- **To check first:** whether approval is needed, how long it takes, and what
  the flow gives us (payments on the seller's account; webhooks). The builder
  confirms with Razorpay's current documentation before building.

### Cash on delivery (India)

- A switch in Settings → Payments, off by default, shown for stores whose
  country is India.
- The seller sets an optional order limit (default ₹5,000) and an optional
  extra charge shown to the buyer at checkout.
- An order placed with cash on delivery is "Awaiting payment" until the
  seller marks it paid, which they do when the courier remits. It counts as a
  sale for the dashboard only once paid.
- Returns to origin (buyer refuses the parcel) are the seller's risk; the
  setting says so in one line.

## Not now, and when to revisit

- **Cashfree, or another Indian gateway.** Razorpay already gives Indian
  buyers UPI, cards, netbanking and wallets, so a second gateway adds no new
  way to pay. It does double the checkout, webhook, refund and reconciliation
  code we must keep correct. Revisit if sellers are refused by Razorpay's
  onboarding, or ask for Cashfree's rates; then it is the second-choice
  gateway, not an extra button at checkout.
- **Manual UPI or bank transfer.** Common among small Instagram sellers, but
  payment can't be confirmed automatically, so orders sit in limbo and buyers
  can be misled. Revisit only with a design for confirming payment.
- **PayPal.** International buyers are covered by Stripe's cards and wallets.

## Constraints

- Credentials: platform-level Stripe and Razorpay secrets (for Connect and
  partner OAuth) live in SSM under `/mark8ly/<stage>/…`; per-seller tokens, if
  any, under `/mark8ly/<stage>/tenants/<tenant-id>/…`. Never in source, plain
  environment variables, logs or CLI arguments (AGENTS.md).
- Webhooks for connected accounts are verified and routed to the right store.
- Payments, shipping and the setup checklist's "Set up a payment gateway"
  step keep working for sellers mid-migration.
- The "Connect payments" how-to video is recorded after this ships.

## Left to the builder

- Stripe Connect account type and onboarding flow details, within "the seller
  owns the account, no application fee".
- How existing key-connected Stripe sellers are migrated.
- Cash on delivery's order-state names, within the existing order model.

## Open questions

None for the owner. Razorpay partner terms are checked by the builder first.
