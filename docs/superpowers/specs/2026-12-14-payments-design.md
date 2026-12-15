# Payments: one-click connection and more ways to pay — design

Date: 2026-12-14
Status: approved by the owner on 2026-12-15 ("work on connect payment gateways"); revised the same day: no Razorpay partner account for now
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
3. An Indian seller with no payment account is walked through opening one on
   Razorpay's own site, then connects it by pasting two keys that Mark8ly
   checks on the spot, with a how-to video beside every step.

## Non-goals

- Cashfree, PayU, PhonePe PG or a second Indian gateway, for now. See
  "Not now".
- PayPal. It stays off.
- Manual "pay to my UPI ID or bank account" checkout. See "Not now".
- Cash on delivery. Decided by the owner: not offered.
- Changing Mark8ly's own subscription billing.

## Anti-goals

- A seller's secret key stored unencrypted, logged or shown again in full.
  Stripe sellers move to one-click connection and their stored key is
  deleted; Razorpay keys stay encrypted in the database until Razorpay
  one-click exists.
- A provider list so long that each one is half-tested. Every provider we
  list is tested end to end: checkout, webhook, refund, payout reporting.
- Mark8ly taking a cut of sales. The pricing promise is "no platform fee on
  sales"; a platform account must not add an application fee.

## The line-up

| Market | Provider | How the seller gets set up | What buyers get |
| --- | --- | --- | --- |
| Everywhere except India | Stripe | One click (Stripe Connect): sign in to Stripe or create an account there, approve, return connected | Cards, Apple Pay, Google Pay, and local methods Stripe offers in that country, such as Afterpay in Australia |
| India | Razorpay | Guided sign-up on Razorpay's site, then paste two keys that Mark8ly checks on the spot | Cards, UPI, netbanking, wallets |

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

### Razorpay: guided sign-up, keys checked on the spot

Owner decisions (2026-12-14/15): no Mark8ly Razorpay account for now ("as we
are not taking a cut from sales we dont need the account"); Tesserix is
registered in Australia, not India.

Why Razorpay and not Stripe for India: Stripe in India is limited for new
accounts, and an Australian Connect platform can reach Indian accounts only
through cross-border payouts with separate charges and transfers, which
puts Mark8ly in the flow of funds. Razorpay is already integrated (cards,
UPI, netbanking) and lets an individual open an account with a PAN and a
bank account.

- **"Set up payments" for an Indian seller** opens a short guide: open a
  Razorpay account on razorpay.com (link opens in a new tab), finish KYC
  there, switch to Live mode, generate API keys. Each step has a screenshot
  and the "Connect payments" how-to video. PAN, bank and identity documents
  never pass through Mark8ly.
- **Two clearly labelled fields**, Key ID and Key Secret, with the format
  checked as they type (`rzp_live_…` / `rzp_test_…`; the publishable-key
  mistake is caught before saving).
- **Keys are checked on save** with a harmless read-only call to Razorpay.
  A wrong or test key is explained in plain words; a working key shows
  "Connected" with the account's name.
- **Webhooks are set up for the seller** where Razorpay's API allows it;
  otherwise the guide shows the exact URL and secret to paste, with a
  "Check webhook" button.
- Keys are stored encrypted in the database, as payment keys are today
  (AGENTS.md), never shown again in full.
- Payments land in the seller's own Razorpay account; Mark8ly takes no
  commission.

**Later, not now:** Razorpay's partner programme accepts partners based
outside India and costs nothing, and would give one-click connection
(OAuth) and sign-up links. Revisit when Indian sign-ups justify it; it
needs the owner to open a partner account.

## Not now, and when to revisit

- **Cashfree, or a second Indian gateway.** Razorpay already gives Indian
  buyers UPI, cards, netbanking and wallets, so a second gateway adds no new
  way to pay, and doubles the checkout, webhook, refund and reconciliation
  code we must keep correct.
- **Manual UPI or bank transfer.** Common among small Instagram sellers, but
  payment can't be confirmed automatically, so orders sit in limbo and buyers
  can be misled. Revisit only with a design for confirming payment.
- **PayPal.** International buyers are covered by Stripe's cards and wallets.

## Constraints

- Credentials: the platform-level Stripe Connect secret lives in SSM under
  `/mark8ly/<stage>/…`; per-seller tokens and Razorpay keys are stored
  encrypted in the database with the SSM-held encryption key. Never in
  source, plain environment variables, logs or CLI arguments (AGENTS.md).
- Webhooks for connected accounts are verified and routed to the right store.
- Payments, shipping and the setup checklist's "Set up a payment gateway"
  step keep working for sellers mid-migration.
- The "Connect payments" how-to video is recorded after this ships.

## Left to the builder

- Stripe Connect account type and onboarding flow details, within "the seller
  owns the account, no application fee".
- How existing key-connected Stripe sellers are migrated.
- Which read-only Razorpay call validates keys, and whether webhooks can be registered by API.

## Open questions

None for the owner.
