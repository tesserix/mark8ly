# Stripe billing webhook — the three lists

This page covers Mark8ly subscription billing. For merchant checkout use [Stripe onboarding for web and CLI](../cli/stripe-onboarding.md). Keep billing, Connect and individual store endpoint secrets separate.

An event only does work if it appears in **all three** of these. Two live in
this repo and are kept in step by `TestAllowlistMatchesHandlers`
(`internal/billing/dispatch/allowlist_parity_test.go`). The third is a
dashboard setting that nothing in CI can see, which is why it is written down
here.

| # | List | Where |
|---|------|-------|
| 1 | Enabled events on the Stripe endpoint | Stripe Dashboard → Event destinations |
| 2 | `STRIPE_ALLOWED_EVENT_TYPES` | `pkg/config/config.go` (default; no chart overrides it) |
| 3 | Dispatcher handler map | `internal/billing/dispatch/dispatcher.go` |

## The subscription set

Every destination pointed at the billing webhook must enable exactly these
thirteen:

```
charge.refunded
checkout.session.completed
customer.subscription.deleted
customer.subscription.updated
customer.updated
invoice.finalized
invoice.paid
invoice.payment_action_required
invoice.payment_failed
payment_method.attached
payment_method.detached
radar.early_fraud_warning.created
radar.early_fraud_warning.updated
```

## Endpoint requirements

- **Host must be `api.mark8ly.com`.** The route is mounted on
  marketplace-api (`cmd/marketplace-api/main.go`). `admin.mark8ly.com` routes
  to the admin frontend (tesserix-k8s `virtualservice-wildcard.yaml`) and has
  no such path — a destination pointed there is a 404 that reports a 0% error
  rate until something is actually sent.
- **Path is `/webhooks/stripe-billing`.** Not `/api/v1/...`; that prefix
  belongs to the per-store Connect webhook provisioned by
  `internal/payment/stripewebhook/provision.go`, which is a different
  subsystem.
- **Payload style must be Snapshot.** Every handler reads `data.object`
  (`internal/webhookevents/customerid.go`, `dispatch/handlers.go`). There is
  no thin-event code path; a Thin destination parses to nothing.
- **One destination per mode.** Sandbox destinations must not point at the
  production host. They would fail signature verification against the live
  `STRIPE_BILLING_WEBHOOK_SECRET` — correct, but by luck of mismatched
  secrets, not by design.

## Why a 0% error rate is not evidence

Stripe reports errors as a fraction of deliveries. A destination that has
never been sent anything — because the event type is not in list (1) — shows
0% forever, with a flat activity sparkline. Read the sparkline, not the
percentage.

This is how two defects survived: `invoice.finalized` had a handler but was
missing from list (2), and `radar.early_fraud_warning` sat in lists (2) and
(3) under a name Stripe does not emit. Both were answered `200` and recorded
as processed. Neither had ever run.

## Store onboarding release checks

For Connect, register the redirect `https://admin.<base>/payments/stripe/callback` and a destination for **connected accounts** at `https://api.<base>/api/v1/connect-webhooks/stripe`. Use `dev.mark8ly.com` for the development base and `mark8ly.com` for production. Subscribe to the four checkout events in the [owner guide](../cli/stripe-onboarding.md#verify-checkout) plus `account.application.deauthorized`. Verify the account and mode in Stripe before enabling access.

Platform operators must provision separate encrypted SSM parameters under `/mark8ly/<stage>/stripe/` named `connect-client-id`, `connect-secret-key` and `connect-webhook-secret`. Check names and types without displaying values. Production Connect remains disabled until the live platform and destination are ready. The direct-key flow uses the merchant's store-specific endpoint and requires none of these three platform credentials.

For a failed setup, compare the store configuration timestamp and status with the staff notification. Confirm whether Stripe created the destination. Never delete a destination to recover its secret. An unreferenced encrypted parameter can remain after a failed save or a change of connection. Reconcile references by tenant, store, mode and generation before requesting approval for retirement. Application roles cannot delete parameters.

The storefront payment history now keeps an event envelope and local correlation IDs. This does not rewrite earlier webhook payloads or change the separate billing event store. Existing historical data is subject to its retention policy. Verify retention jobs independently before claiming any historical cleanup.

### Staff notifications and recovery

A successful owner key save, Stripe Connect completion or ShipStation save writes the configuration and the staff inbox record in one PostgreSQL transaction. On AWS, that same transaction enqueues the push in `merchant_push_outbox` using the notification UUID as its primary key. An enqueue failure rolls back the configuration and success notice. Failed key or carrier provisioning attempts can record a separate failure notice if the database is available. Never retry a Stripe or ShipStation write just to resend a notification.

The backend worker claims pending pushes with `SKIP LOCKED`, retries up to five attempts and reclaims abandoned claims after two minutes. Delivery is at least once. A crash after device submission but before acknowledgement can cause a duplicate device alert. The inbox remains authoritative. Sent and exhausted entries have seven-day retention. Check the worker and counts before intervening. Never export notification bodies, key values or device tokens.

```sql
SELECT count(*) FILTER (WHERE attempts < 5) AS pending,
       count(*) FILTER (WHERE attempts >= 5) AS exhausted,
       min(created_at) AS oldest_unsent
FROM merchant_push_outbox
WHERE sent_at IS NULL AND type = 'system_alert';
```
