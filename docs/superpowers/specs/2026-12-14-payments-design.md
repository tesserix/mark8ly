# Payments: one-click connection and more ways to pay — design

Date: 2026-12-14
Status: draft, awaiting owner approval (revised after owner feedback, 2026-12-14)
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
netbanking) and PayPal (switched off in migration 000121).

The owner's priority for India (2026-12-14): "we need to have a simple gateway
for sellers to register in India". Stripe covers the other regions well.

## Goals

1. An owner connects Stripe or Razorpay by signing in to that provider and
   approving, with no keys typed or seen.
2. Buyers see the ways they actually like to pay in each market, without the
   owner configuring each one.
3. An Indian seller with no payment account can sign up for one from inside
   Mark8ly in minutes, as an individual with just a PAN and a bank account, no
   registered business or GST needed.

## Non-goals

- Cashfree, PayU, PhonePe PG or a second Indian gateway, for now. See
  "Not now".
- PayPal. It stays off.
- Manual "pay to my UPI ID or bank account" checkout. See "Not now".
- Cash on delivery. Decided by the owner: not offered.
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

| Market | Provider | How the seller gets set up | What buyers get |
| --- | --- | --- | --- |
| Everywhere except India | Stripe | One click (Stripe Connect): sign in to Stripe or create an account there, approve, return connected | Cards, Apple Pay, Google Pay, and local methods Stripe offers in that country, such as Afterpay in Australia |
| India | Razorpay | Sign up for Razorpay from inside Mark8ly (as a Razorpay partner), or connect an existing Razorpay account in one click | Cards, UPI, netbanking, wallets |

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

### Razorpay: sign up from inside Mark8ly

Why Razorpay and not Cashfree as the Indian gateway: Razorpay is already
integrated in our checkout (cards, UPI, netbanking), and both offer the same
kind of platform sign-up, so Razorpay is the smaller build. Cashfree's
Embedded Payments is the fallback if Razorpay's partner application is
refused or stalls.

- Mark8ly applies to Razorpay's partner programme now, because approval
  gates everything below.
- **A seller with no Razorpay account** taps "Set up payments", and signs up
  for a Razorpay account linked to Mark8ly as an individual or a business.
  Prefer the route where the seller completes KYC on Razorpay's own pages
  (a partner sign-up link), so PAN, bank and identity documents never pass
  through Mark8ly. Use Razorpay's onboarding APIs, where Mark8ly collects
  those details and sends them on, only if that route doesn't exist; that
  would put identity data on our servers and needs its own privacy review.
- **A seller who already has Razorpay** connects it in one click, if the
  partner programme gives us an account-connection flow; otherwise with
  their API keys as today, through the rewritten form below.
- Until approval: the key form stays, rewritten with a short "where to find
  these" guide and a how-to video.
- Payments land in the seller's own Razorpay account; Mark8ly takes no
  commission.
- **To check first:** which partner type fits a SaaS store builder, approval
  time, whether individuals without GST can be activated through the partner
  route, how long activation takes after KYC, and how webhooks reach us for
  linked accounts. The builder confirms against Razorpay's current partner
  documentation before designing screens.

## Not now, and when to revisit

- **Cashfree, or a second Indian gateway.** Razorpay already gives Indian
  buyers UPI, cards, netbanking and wallets, so a second gateway adds no new
  way to pay, and doubles the checkout, webhook, refund and reconciliation
  code we must keep correct. Cashfree's Embedded Payments (a ready-made
  sign-up link for sellers) becomes the plan if Razorpay's partner
  application is refused or stalls.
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
- Which Razorpay partner route, within "KYC on Razorpay's pages if at all possible".

## Open questions

None for the owner. Razorpay partner terms are checked by the builder first.
