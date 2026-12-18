---
title: "Setting Up Payments"
category: "Store Setup"
order: 3
---

To accept payments, sign in as the **store owner** and open [Settings → Payments](/settings/payments). The available providers depend on your store country. Choose one Stripe setup method per store. If Stripe is already active, check the account and mode before replacing anything.

## Connect Stripe without copying keys

1. **Get ready.** Select **Set up Stripe** or **Edit**, then **Continue**. For a new account, have your business details, proof of identity and payout bank details ready.
2. **Connect your account.** Select **Connect with Stripe**. If you already use keys, approving the switch will replace that setup. On Stripe, sign in or create an account, choose the correct business, complete verification and approve access. Keep this browser session open.
3. **Verify your account.** Back in Mark8ly, check the account ID and mode and select **Verify connection**. This checks account access and whether charges and payouts are enabled. Review any remaining payment and payout requirements in the [Stripe Dashboard](https://dashboard.stripe.com/).

Already started? Reopen **Edit** to check the saved account. If access was revoked, choose **Reconnect Stripe**. If the return failed, start again from the correct store. Connect handles payment notifications through Mark8ly, so you can skip the API key instructions.

## Connect a Stripe sandbox with a key

Use this alternative if your store only offers **Add credentials**, or if you manage your own Stripe keys.

1. In the Stripe Dashboard, choose your sandbox. Under **Developers → API keys**, create a restricted test key with **Write** access to **Checkout Sessions** and **Webhook Endpoints and Event Destinations**. Other actions such as refunds may need additional permissions.
2. In Mark8ly, open **Stripe → Set up Stripe** or **Edit**, then **Advanced · Configure API keys**. If the card shows **Add credentials**, select that instead.
3. Choose **Test mode**. Paste a restricted test key (`rk_test_`) or secret test key (`sk_test_`) into **Secret API key**. A publishable key (`pk_`) cannot create a Stripe Checkout session.
4. For a new setup, leave **Webhook signing secret** untouched. Mark8ly will try to register the destination and store the signing secret. If you already have a Stripe endpoint for this store, provide its matching `whsec_` signing secret if Mark8ly has no saved secret. Mark8ly keeps the existing destination.
5. On your test store, tick **Active**, select **Save configuration** and refresh. Check your staff notifications. If setup fails, the previous configuration stays in place. In **Stripe → Workbench → Webhooks**, check the destination for your store is enabled for `checkout.session.completed`, `payment_intent.succeeded`, `payment_intent.payment_failed` and `charge.refunded`.

## Continue with the CLI

The CLI can configure checkout for an existing sandbox or check what you set up on the web. Stripe sign-in, business verification and Connect approval happen in your browser.

1. Run `mark8ly login https://YOUR-STORE-ADMIN-HOST` with your actual admin URL. Approve **Allow store configuration**. Advanced operations are unnecessary.
2. Run `mark8ly status`, `mark8ly get settings/supported-providers` and `mark8ly get settings/payments`. Check the selected store. If Stripe is configured, check its mode and connection type before making changes.
3. For a new key connection, run `mark8ly schema settings/payments`. Send JSON with `api_key`, `mode` set to `test` and `is_active` set to `true` through stdin to `mark8ly request PUT settings/payments/stripe --file -`. Use a hidden prompt or secret manager. Never paste keys into command arguments or shell history. Omit `secret_key` and leave out `webhook_secret` for automatic setup.
4. Run `mark8ly get settings/payments` again. Look for an active test configuration. Key connections need a saved webhook signing secret. Connect accounts show an account ID instead. If setup fails, check Stripe permissions and the destination before trying again.

## Test a payment

1. Confirm **Test** mode, open your storefront, add an item and choose an available delivery option. Select Stripe and place the order.
2. Check that Stripe Checkout says **Sandbox** or **Test mode**. Use [Stripe’s test card](https://docs.stripe.com/testing) `4242 4242 4242 4242`, a future expiry and any three-digit CVC. Never use test cards in live mode.
3. Match the order number, currency and total in [Orders](/orders) and **Stripe → Transactions**. Expect **Paid** in Mark8ly and **Succeeded** in Stripe. The **Test connection** button alone cannot verify a payment.
4. If Stripe succeeded but Mark8ly still says pending, do not pay again. For key connections check the webhook delivery and signing secret in the same sandbox. For Connect contact support with the order number and time. Never share credentials or card details.

## Before taking live payments

On a production store the key form is locked to **Live mode**. Use **Add credentials** with a dedicated restricted live key (`rk_live_`) and the same permissions as above. Use the live destination's signing secret only if that destination already exists. Verify the connection before enabling **Active**. Live checkout charges real money.

Keep test credentials in your test store. Complete any outstanding Stripe requirements and confirm the intended production account, live mode, payment capabilities and notification setup separately. Sandbox keys and webhook secrets cannot be reused for live payments.

## Connecting Razorpay

1. In the Razorpay Dashboard, go to **Settings → API Keys** and copy your **Key ID** and **Key Secret**.
2. Paste them into the Razorpay section of Mark8ly's payment settings.
3. Activate the gateway.

Razorpay handles currency conversion and payment-method selection automatically based on the customer's location. UPI is offered for Indian customers, and international cards work seamlessly for everyone else.

## Managing transactions

Every order shows a payment status in the **Orders** view. The lifecycle is:

- **pending** — checkout started, waiting for the gateway.
- **authorized** — funds reserved on the customer's card.
- **paid** — payment received, with bank payout tracked separately.
- **failed** — the gateway declined the charge.
- **refunded** — full or partial refund issued.

Issue refunds directly from the order detail page — no need to leave Mark8ly.

For chargebacks and disputes, manage them through your gateway's dashboard. Mark8ly records the dispute status on the order, but resolution happens between you, the customer, and the gateway.

## Security and compliance

Enter card details only on the payment provider’s checkout page. All processing happens through your gateway's secure infrastructure.

- API keys are encrypted at rest.
- All traffic uses TLS in transit.
- Webhooks from Stripe and Razorpay are verified by signature.

> If you suspect a key has been compromised, **rotate it immediately** in the gateway's dashboard, then update the credentials in Mark8ly.
