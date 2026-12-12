# Mark8ly

[![CI](https://github.com/tesserix/mark8ly/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/tesserix/mark8ly/actions/workflows/ci.yml)
[![Logging smoke](https://github.com/tesserix/mark8ly/actions/workflows/logging-smoke.yml/badge.svg?branch=main)](https://github.com/tesserix/mark8ly/actions/workflows/logging-smoke.yml)
[![PII leak guard](https://github.com/tesserix/mark8ly/actions/workflows/pii-leak-guard.yml/badge.svg?branch=main)](https://github.com/tesserix/mark8ly/actions/workflows/pii-leak-guard.yml)

## Download the latest CLI

The default download is the [latest successful development build](https://github.com/tesserix/mark8ly/releases?q=cli-v&expanded=true). Every successful `main` CLI build publishes a development prerelease such as `1.0.0-dev.gCOMMIT`; the download instructions select the newest build automatically.

| Platform | Development archive | Download |
| --- | --- | --- |
| macOS — Apple Silicon | `mark8ly_darwin_arm64.tar.gz` | [Development builds](https://github.com/tesserix/mark8ly/releases?q=cli-v&expanded=true) |
| macOS — Intel | `mark8ly_darwin_amd64.tar.gz` | [Development builds](https://github.com/tesserix/mark8ly/releases?q=cli-v&expanded=true) |
| Linux — ARM64 | `mark8ly_linux_arm64.tar.gz` | [Development builds](https://github.com/tesserix/mark8ly/releases?q=cli-v&expanded=true) |
| Linux — x86-64 / Windows WSL | `mark8ly_linux_amd64.tar.gz` | [Development builds](https://github.com/tesserix/mark8ly/releases?q=cli-v&expanded=true) |

For a direct download with GitHub CLI, select your archive from the table and run:

```sh
archive=mark8ly_darwin_arm64.tar.gz
dev_tag=$(gh release list --repo tesserix/mark8ly --limit 100 --exclude-drafts --json tagName --jq '[.[] | select(.tagName | test("^cli-v[0-9]+\\.[0-9]+\\.[0-9]+-dev\\.g[0-9a-f]{12}$"))][0].tagName')
test -n "$dev_tag" && test "$dev_tag" != null
gh release download "$dev_tag" --repo tesserix/mark8ly --pattern "$archive" --pattern SHA256SUMS --pattern build.json
```

### Production releases

Use the [latest stable production release](https://github.com/tesserix/mark8ly/releases/latest) explicitly when targeting production. Stable versions (`v1.0.0`, `v1.0.1`, …) publish only after an approved production promotion succeeds. GitHub's `releases/latest` pointer follows production only; development downloads use the selection above.

[Install, authenticate and use the CLI](cli/README.md) · [Development-store walkthrough](docs/cli/end-to-end-development.md) · [Release/channel policy](docs/cli/aws-release.md)

Each archive includes source-pinned documentation; `build.json` records its channel, version and source, and `SHA256SUMS` verifies the assets. PR packages are workflow artifacts. Packages are standalone; Go and Node are not needed to run them. Native Windows authentication is not yet supported; use WSL with the matching Linux architecture.

Multi-tenant commerce platform — the consolidated monorepo carrying
every mark8ly frontend app, Go service, and shared package. Each tenant
gets `{slug}-admin.mark8ly.com` (admin) and `{slug}.mark8ly.com`
(storefront); onboarding happens via a magic-link flow at
`mark8ly.com/onboarding`.

> **Status:** production on `mark8ly.com`. The CI workflow gates every
> merge with `npm audit`, `govulncheck` (per Go service), and a Trivy
> scan; security failures email the distribution list
> (see [Security](#security)).

---

## Repo layout

```
mark8ly/
├── apps/
│   ├── admin/               Next.js 16 tenant admin dashboard (port 4202)
│   ├── storefront/          Next.js 16 customer storefront (port 4203)
│   ├── onboarding/          Next.js 16 marketing + onboarding wizard (port 4201)
│   └── mobile-admin/        (stub) future Expo admin
├── services/
│   ├── marketplace-api/     Go — catalog, orders, checkout, billing, sign-in and sessions,
│   │                        and the platform routes (tenants, onboarding) under /platform
│   ├── products/            Go — product catalog
│   ├── categories/          Go — category taxonomy
│   ├── customers/           Go — customer profiles
│   ├── coupons/             Go — discount codes
│   ├── payment/             Go — Stripe + Razorpay gateways
│   └── tax/                 Go — tax engine
├── packages/
│   ├── ui/                  Shared React compositions
│   ├── platformauth/        Go — signed service-to-service request verification
│   ├── eslint-config/
│   └── typescript-config/
├── infra/                   docker-compose dev stack (infra/dev), AWS (infra/aws), OpenFGA model
├── docs/                    Architecture, migrations, planning, postmortems
└── .github/workflows/       CI + security + base-image-refresh
```

Each Go module owns its own `go.mod`; `go.work` ties marketplace-api and
packages/platformauth together for local builds. Frontends share a single `package.json` via
npm workspaces.

---

## Quick start

```bash
# 1. Install JS deps (npm workspaces)
npm install

# 2. Bring up the local stack: Postgres, cognito-local (Cognito
#    stand-in) and marketplace-api on :8091 (see infra/dev/docker-compose.yml).
#    The Next apps run on the host (`cd apps/<app> && npm run dev`).
make dev

# 3. Visit
open http://localhost:4201    # onboarding
open http://localhost:4202    # admin (once a tenant exists)
open http://localhost:4203    # storefront
```

`make dev` needs no cloud credentials: every value the stack reads is a
dev-only constant in `infra/dev/docker-compose.yml`, mirroring the AWS
configuration in `infra/aws/sst.config.ts`.

## Common commands

```bash
make help                                # every target with a one-line description
make dev                                 # full local stack
make dev-down                            # stop the stack
make dev-clean                           # stop + wipe Postgres volume
make dev-logs                            # tail container logs

make build                               # turbo build every workspace
make test                                # go + ts unit tests
make test-int                            # go integration tests (needs make dev running)
make lint                                # every linter
make check-types                         # tsc --noEmit across TS workspaces
make e2e                                 # Playwright suite against make dev

make migrate-up                          # marketplace-api migrations (reads DATABASE_URL)
make migrate-down                        # roll back one migration
make migrate-version
make migrate-new NAME=add_tenants
make seed                                # platform reference data (countries, currencies...)

make go-build                            # go build every Go module
make go-tidy                             # go mod tidy every Go module
```

---

## Architecture (one page)

- **Hostname-based tenant isolation** — Next.js middleware resolves
  subdomain → tenant via marketplace-api's `/platform` routes, then pins `x-tenant-id` on
  every downstream request. That header always overrides JWT claims to
  avoid cross-tenant smear.
- **Session auth** — marketplace-api owns the HttpOnly session cookie
  (sign-in against Cognito on AWS, cognito-local in `make dev`); the
  admin/storefront never see a raw JWT.
- **Roles** — role chain is `owner` → `admin` → `manager` → `staff`
  → `viewer`. Derived permissions (`can_manage_settings`,
  `can_read_settings`, …) come from `infra/openfga/model.fga`, answered
  from Postgres (`AUTHZ_BACKEND=postgres`) or OpenFGA (`AUTHZ_BACKEND=fga`).
- **Istio wildcard routing** — `*-admin.mark8ly.com` → admin,
  `*.mark8ly.com` → storefront. Custom domains are provisioned by
  `tenant-router-service` (clones the wildcard VS templates).
- **Pub/Sub events** — every write emits a domain event on
  `mp-<domain>-events`; `notification-hub` fans them out as in-app
  notifications and email/SMS.
- **Knative + ArgoCD** — every service/app ships as a Knative ksvc in
  the `marketplace` namespace; Helm charts live in `tesserix-k8s`.

Deep dive in [`docs/architecture.md`](./docs/architecture.md).

---

## Security

CI runs a reusable security workflow per change:

| Check           | Scope                                                                                 |
| --------------- | ------------------------------------------------------------------------------------- |
| `npm audit`     | HIGH+ on the production workspaces (`admin`, `storefront`, `onboarding`, `@repo/ui`). |
| `govulncheck`   | Per Go module (`marketplace-api`, `platformauth`). Reachability-narrowed CVEs.        |
| `Trivy` (image) | CRITICAL + HIGH on every published image, `ignore-unfixed: true`.                     |

All three fail the build on finding. On failure, the
`notify-security-failure` job in
[`.github/workflows/reusable-security.yml`](./.github/workflows/reusable-security.yml)
emails the distribution list (`samyak.rout@gmail.com`,
`mahesh.sangawar@gmail.com`, `unidevidp@gmail.com`) via Gmail SMTP.
Requires `SMTP_USERNAME` and `SMTP_PASSWORD` repo secrets.

`.github/workflows/base-image-refresh.yml` listens for the weekly
`tesserix-base-images-updated` event from
[`tesserix/base-docker-images`](https://github.com/tesserix/base-docker-images)
and dispatches `ci.yml` on `main`, so base-image CVE fixes propagate
without a manual trigger.

---

## Deploy

- **Images** — `ghcr.io/tesserix/mark8ly-<app|service>` built by
  `ci.yml` on every push to `main`. Base images are
  `ghcr.io/tesserix/base-*:latest` (weekly Trivy-gated rebuilds).
- **Knative** — `kubectl patch ksvc <name> -n marketplace` with a
  fresh timestamp annotation rolls the service after a successful
  build.
- **ArgoCD** — Helm values, External Secrets, VirtualServices, and the
  DB schema bootstrap cronjob all live in `tesserix-k8s`. ArgoCD
  auto-syncs with `prune: true` + `selfHeal: true`. Never
  `kubectl apply` directly.

## Knative ksvc names

| App / service   | Image                     | ksvc                     |
| --------------- | ------------------------- | ------------------------ |
| admin           | `mark8ly-admin`           | `marketplace-admin`      |
| storefront      | `mark8ly-storefront`      | `mp-storefront`          |
| onboarding      | `mark8ly-onboarding`      | `marketplace-onboarding` |
| marketplace-api | `mark8ly-marketplace-api` | `mp-marketplace-api`     |
| products        | `mark8ly-products`        | `mp-products`            |
| categories      | `mark8ly-categories`      | `mp-categories`          |
| customers       | `mark8ly-customers`       | `mp-customers`           |
| coupons         | `mark8ly-coupons`         | `mp-coupons`             |
| payment         | `mark8ly-payment`         | `mp-payment`             |
| tax             | `mark8ly-tax`             | `mp-tax`                 |

---

## Required repo secrets

| Secret             | Used by                                                 |
| ------------------ | ------------------------------------------------------- |
| `PKG_READ_TOKEN`   | Installing `@tesserix/web` from GHCR in every Next app  |
| `GO_PRIVATE_TOKEN` | `GOPRIVATE=github.com/tesserix/*` for `go-shared`       |
| `SMTP_USERNAME`    | `reusable-security.yml` notify job                      |
| `SMTP_PASSWORD`    | `reusable-security.yml` notify job (Gmail app password) |

WIF provider + CI service account are repo variables.

---

## Environment files

Every app and service ships a `.env.example` listing every variable it
reads. The local compose stack uses dev-only constants; deployed
environments read real values from their secret stores.

```
apps/admin/.env.example
apps/storefront/.env.example
apps/onboarding/.env.example
services/marketplace-api/.env.example
# (and one per service)
```

---

## Further reading

1. [`docs/architecture.md`](./docs/architecture.md) — one-page
   diagram + why
2. [`docs/migrations.md`](./docs/migrations.md) — adding and testing
   schema changes
3. [`docs/planning/`](./docs/planning) — phase plans, ADRs,
   postmortems
