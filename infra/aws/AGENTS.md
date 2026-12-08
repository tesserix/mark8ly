# AWS development email

The owner-approved exception to the repository SSM default is the development
Resend sending key: use the shared Secrets Manager secret referenced by
`/platform/development/messaging/resend-api-key-arn`. Foundation owns its metadata.
All dev API, worker, and Cognito email consumers must use that same ARN.

Copy the existing OpenBao-synced key unchanged through in-memory authenticated
APIs. Keep values out of source, Terraform state, logs, arguments, and plain
Lambda environment variables. Retain the dev recipient allowlist: production
customer data is present. Other credentials and production retain their existing
storage and delivery rules. See README for the runtime wiring.
