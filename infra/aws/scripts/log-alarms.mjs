// Payment and billing failures, counted by CloudWatch metric filters on marketplace-api's JSON
// log lines (slog's "msg"). No metrics client in the request path: the lines are already written.
// A trailing * matches by prefix. log-alarms.test.mjs fails when a message leaves the Go source.
// docs/runbooks/alarms.md says what to do when each one fires: keep the two in step.
export const LOG_ALARMS = [
  {
    metric: "CheckoutFailures",
    description: "Checkout failing: shoppers or sellers hit a 500 while paying",
    threshold: 3,
    period: 900,
    messages: [
      "checkout_ext: unhandled error",
      "storefront checkout: unhandled error",
      "trial subscribe failed",
      "trial subscribe: could not attach a stripe customer",
      "change_plan: could not attach a stripe customer",
      "change_plan: unmapped error",
    ],
  },
  {
    metric: "PaymentWebhookFailures",
    description: "Store payment webhooks (Stripe, Razorpay) failing: orders may not be marked paid",
    threshold: 3,
    period: 900,
    messages: [
      "webhook: signature verification failed",
      "connect webhook: signature verification failed",
      "webhook: gateway config fetch failed",
      "webhook: api_key decrypt failed",
      "webhook: signing_secret decrypt failed",
      "webhook: secret_key decrypt failed",
      "webhook: gateway instantiation failed",
      "webhook: failed to insert event record",
      "webhook: failed to update payment transaction",
      "webhook: order confirm failed",
      "webhook: failed to update refund transaction",
    ],
  },
  {
    metric: "BillingWebhookFailures",
    description: "mark8ly billing webhooks (Stripe) failing: Stripe is retrying them",
    threshold: 3,
    period: 900,
    messages: [
      "stripe: dispatch failed*",
      "stripe: InsertIfNew failed",
      "stripe: could not load the existing event",
    ],
  },
  {
    metric: "BillingWebhookManualReview",
    description: "A billing webhook hit its retry cap and needs an operator (cmd/webhook-replay)",
    threshold: 1,
    period: 300,
    messages: ["stripe: dispatch failed past the retry cap*", "orphan: event flagged for manual review"],
  },
  {
    metric: "BillingDrift",
    description: "Nightly reconciliation found a subscription that differs between mark8ly and Stripe",
    threshold: 1,
    period: 3600,
    messages: ["reconciliation: drift detected"],
  },
  {
    metric: "BillingJobFailures",
    description: "A billing job (reconciliation, dunning, payment reminders) failed",
    threshold: 1,
    period: 3600,
    messages: [
      "reconciliation cron failed",
      "reconciliation: check failed",
      "dunning ladder cron failed",
      "dunning ladder: row failed; continuing",
      "dunning emails cron failed",
      "dunning emails: day batch failed",
      "SCA reminders cron failed",
    ],
  },
];

export const filterPattern = (messages) =>
  `{ ${messages.map((m) => `($.msg = "${m}")`).join(" || ")} }`;
