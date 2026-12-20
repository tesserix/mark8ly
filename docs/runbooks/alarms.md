# Alarms

Every CloudWatch alarm in `infra/aws/sst.config.ts`, what it measures and what to do when it
fires. Alarms are named `mark8ly-<stage>-<Name>` and post to the stage's `Alerts` SNS topic,
which the `AlertsToSlack` function forwards to the Slack webhook in SSM
`/mark8ly/<stage>/slack/alerts-webhook`. Each alarm posts again when it returns to OK.

## Finding the log lines

The payment and billing alarms count log lines. To see the lines behind one, open CloudWatch
Logs Insights on the three API log groups (`/aws/lambda/<MarketplaceAdmin function>`,
`/aws/lambda/<MarketplaceStorefront function>` and the Backend group
`/sst/cluster/<cluster>/<Backend service>/marketplace-workers`) and run:

```
fields @timestamp, msg, event_id, event_type, store_id, drift_type, retry_count
| filter msg like /<message from the table below>/
| sort @timestamp desc
```

Error text is redacted in logs by design (`pkg/logger/redact.go`): the line gives the event or
store id and the error type, not the message.

## Payment, webhook and billing alarms (both stages)

Metric filters on marketplace-api's JSON logs, in namespace `mark8ly/<stage>`. The message
lists live in `infra/aws/scripts/log-alarms.mjs`; its test fails when a Go log line they match
is renamed. A trailing `*` matches by prefix. Webhooks are stored in Postgres
(`stripe_webhook_events`), not a queue, so backlog is alarmed on failures and retry caps, not on
queue depth.

| Alarm | Fires when | Log messages counted | What to do |
|-------|------------|----------------------|------------|
| `CheckoutFailures` | 3 or more in 15 minutes | `checkout_ext: unhandled error`, `storefront checkout: unhandled error`, `trial subscribe failed`, `trial subscribe: could not attach a stripe customer`, `change_plan: could not attach a stripe customer`, `change_plan: unmapped error` | Shoppers or sellers are getting a 500 while paying. Check the Stripe and Razorpay status pages, then the error types in the log lines. A single store failing points at its gateway settings; every store failing points at a deploy (roll back) or a provider outage. |
| `PaymentWebhookFailures` | 3 or more in 15 minutes | `webhook: signature verification failed`, `connect webhook: signature verification failed`, `webhook: gateway config fetch failed`, `webhook: api_key decrypt failed`, `webhook: signing_secret decrypt failed`, `webhook: secret_key decrypt failed`, `webhook: gateway instantiation failed`, `webhook: failed to insert event record`, `webhook: failed to update payment transaction`, `webhook: order confirm failed`, `webhook: failed to update refund transaction` | Paid orders may not be marked paid. Signature failures for one store mean its webhook secret in Settings → Payments does not match the provider dashboard; for Stripe Connect, compare `/mark8ly/<stage>/stripe/connect-webhook-secret`. Decrypt failures mean the encryption key changed. Database failures: check `DbCpu`/`DbConnections`. After the fix, check the provider's dashboard for failed deliveries and resend them. Signature failures from unknown sources are probes and can be ignored. |
| `BillingWebhookFailures` | 3 or more in 15 minutes | `stripe: dispatch failed*`, `stripe: InsertIfNew failed`, `stripe: could not load the existing event` | mark8ly's own subscription webhooks (`/webhooks/stripe-billing`) are failing and Stripe is retrying them (the endpoint answers 503). Read `event_type` in the lines. Fix the cause before the retry cap; past it, `BillingWebhookManualReview` fires. |
| `BillingWebhookManualReview` | 1 or more in 5 minutes | `stripe: dispatch failed past the retry cap*`, `orphan: event flagged for manual review` | A billing event stopped retrying and waits for an operator. List the events with `go run ./cmd/webhook-replay -list`, fix the cause, then replay with `-events evt_…`. Close events that can never resolve with `-acknowledge -reason "…"` (see the command's header). |
| `BillingDrift` | 1 or more in an hour | `reconciliation: drift detected` | The nightly pass (02:15 UTC) found a subscription that differs between mark8ly and Stripe. `drift_type` says how: `status_mismatch`, `stripe_not_found`, `locally_missing` or `plan_mismatch`. Compare the store's row in `store_subscriptions` with the subscription in the Stripe dashboard, and correct the side that is wrong. The audit log has a `subscription.reconciliation_drift` event per drift. |
| `BillingJobFailures` | 1 or more in an hour | `reconciliation cron failed`, `reconciliation: check failed`, `dunning ladder cron failed`, `dunning ladder: row failed; continuing`, `dunning emails cron failed`, `dunning emails: day batch failed`, `SCA reminders cron failed` | A billing job did not finish. Reconciliation: a Stripe API error or outage; the next nightly pass retries. Dunning: past-due stores did not move along the ladder or did not get their reminder, so check the `store_id` in the lines and that the Backend is running (`BackendDown`). The jobs are idempotent; they catch up on their next run. |

## Platform alarms

| Alarm | Stage | Fires when | What to do |
|-------|-------|------------|------------|
| `ApiAdmin5xx`, `ApiStorefront5xx` | both | 5 or more 5xx answers from the API function URL in 5 minutes | Look at the function's logs for `http panic recovered` and error lines. If it started with a deploy, roll back. |
| `LambdaErrors` | both | 5 or more errors in 5 minutes summed over the APIs, web servers and Cognito email senders | Find the function in the Lambda console's Errors graph, then read its logs. |
| `AlertsForwarderFailing` | production | The Slack forwarder fails once | Alerts are not reaching Slack. Goes to the `AlertsFallback` topic (email `alerts@mark8ly.com`), not Slack. Check `/mark8ly/production/slack/alerts-webhook` still holds a live Slack webhook. |
| `UptimeMarketing`, `UptimeAdmin`, `UptimeShop` | production | Two failed checks in a row (10 minutes) | The site is down for visitors. Check CloudFront, the web server function and the API. |
| `BackendDown` | production | No CPU reported by the Backend service for 10 minutes | Workers, crons and webhooks retries are stopped. Check the ECS service events; restart with `aws ecs update-service --force-new-deployment`. |
| `DbCpu` | production | Postgres CPU above 80% for 15 minutes | Find the expensive queries in Performance Insights. |
| `DbStorage` | production | Free storage below 2 GB | Raise allocated storage on the instance (aws-foundation). |
| `DbConnections` | production | Above 150 connections for 15 minutes | Check Lambda concurrency and for connection leaks. The limit is about 225. |
| `DbMemory` | production | Freeable memory below 100 MB for 10 minutes | Check for runaway queries; consider a larger instance class. |

## Testing the Slack path

After a deploy, send one test alarm per stage and confirm it reaches the alerts channel:

```
aws cloudwatch set-alarm-state --alarm-name mark8ly-<stage>-BillingDrift \
  --state-value ALARM --state-reason "test: alert path"
```

The alarm returns to OK on its next evaluation, which posts again.
