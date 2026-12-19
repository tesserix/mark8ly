---
title: "Order Management"
category: "Operations"
order: 7
---

Every order in Mark8ly has its own detail page where you'll handle payment, fulfillment, refunds, and customer communication. This article walks through the full lifecycle.

## Order lifecycle

| Status | What it means |
| --- | --- |
| **pending** | Checkout completed, waiting for payment confirmation. |
| **confirmed** | Payment captured (or accepted manually). Ready to fulfill. |
| **fulfilled** | All items are fulfilled. Check tracking separately. |
| **cancelled** | Order voided. Inventory optionally restored. |

Check **payment**, **fulfillment** and **shipment** separately. A paid order can still be waiting for a label. An order can also remain confirmed after fulfillment. Verify delivery against the courier's tracking history.

## Viewing orders

The **Orders** view lists every order across your store with filters for status, payment status, and date range. Each row shows:

- Order number
- Customer email
- Total amount
- Order and payment status
- Time since the order was placed

Click any order to open its detail page — your primary workspace for managing that order. You'll find line items, addresses, payment information, fulfillment history, and notes all in one place.

## Processing payments

Payment status is tracked separately from order status, because an order can be confirmed before payment is captured (for manual payment methods). The states are:

- **pending** — waiting for a charge.
- **authorized** — funds reserved, not yet captured.
- **paid** — payment received, with bank payout tracked separately.
- **failed** — gateway declined.
- **refunded** / **partially refunded** — money returned to the customer.

Stripe reports successful checkout payments through a webhook. If Stripe shows a successful payment but Mark8ly still shows pending, [check the payment setup](/support/help/payments) before attempting another charge.

## Refunds and cancellations

Refunds are issued from the order detail page. You can refund:

- The **full amount**, or
- A **partial amount** (e.g. one item out of several).

Refunds process through the original gateway and typically appear on the customer's statement within 5–10 business days.

**Cancelling** an order changes its status and optionally restores inventory. If payment was already captured, you'll need to issue a refund separately — cancellation does not automatically return funds.

> Always communicate with the customer about cancellations and expected refund timelines. Silence here is the most common cause of support escalations.

## Partial fulfillment

For split shipments, check the items, warehouse and tracking number on each parcel. One delivery event does not establish that the customer received the entire order. Check for existing labels before retrying a shipment.

## Notifications

Check the order confirmation and merchant new-order alert after payment. For tracked shipments, an **In transit** update can trigger a shipping email with tracking. A **Delivered** update can trigger a customer receipt and a merchant in-app notification. A receipt does not prove that a separate dispatch email was sent.

If an email is missing, check the recipient, spam folder and notification preferences. Compare the carrier's scans with the order timeline. Record the order number, missing event and time for support. Avoid rebooking postage to trigger an email.

For paid Easyship orders, follow [Connect Easyship and test one order](/support/help/easyship) to check the export reference and avoid duplicate shipments.

Follow [Configuring Shipping](/support/help/shipping) for the checkout, ShipStation and delivery checks.
