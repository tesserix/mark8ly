# Sentry for the API and web apps

marketplace-api and the Next.js apps (admin, storefront, onboarding) report errors to Sentry once
a stage turns it on. Until then they behave exactly as before: no SDK client, and the browser
never loads the Sentry chunk.

## What is reported

- **marketplace-api**: panics and 5xx answers (`internal/observability/sentry.go`), tagged with
  the route template, method and status only. Release is the git revision (Lambdas: the binary's
  VCS stamp; Backend task: `MARK8LY_RELEASE_SHA`). Environment is the stage (`SENTRY_ENVIRONMENT`).
- **Next.js apps**: server request errors (`onRequestError`) and uncaught browser errors.
  Environment is the stage. No tracing, no replay, no source map upload.
- **Never sent**: the HTTP request (URL, query, headers, cookies, body), the user, breadcrumbs.
  Email addresses in error messages are masked. `sendDefaultPii` is off.

## Turning it on for a stage

1. In Sentry, create the projects: one Go project for marketplace-api and one Next.js project for
   the web apps (they are told apart by URL and environment).
2. In that stage's AWS account, create two Secrets Manager secrets, each holding only the DSN as
   plain text (not JSON), entered through the console or stdin:
   - `/mark8ly/<stage>/sentry/marketplace-api-dsn`
   - `/mark8ly/<stage>/sentry/web-dsn`
3. Set `SENTRY[<stage>] = true` in `infra/aws/sst.config.ts` and deploy. A missing secret fails
   the deploy.
4. Check one test error per app arrives (for example, a 5xx from a development-only route, and
   `throw new Error("sentry test")` from the browser console on each site).

The API's DSN is read at runtime through `SSM_ENV` and the Backend task's secret injection, with
`secretsmanager:GetSecretValue` granted on that one ARN. The web DSN is public by Sentry's design
(it ships in the browser bundle), so it is read at deploy and passed as `NEXT_PUBLIC_SENTRY_DSN`;
it is stored encrypted in Pulumi state and appears in the web server functions' environment.
