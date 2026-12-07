# E2E on the Cognito stack, then delete auth-bff, platform-api and Zitadel

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development. Steps use checkbox (`- [ ]`) syntax.

**Goal:** the e2e suites run against a local stack that matches AWS (marketplace-api alone, Cognito sign-in, Postgres roles), so `services/auth-bff`, `services/platform-api`, Zitadel and OpenFGA can be deleted.

**Architecture:** `infra/dev/docker-compose.yml` runs Postgres, `jagregory/cognito-local` (pinned by digest) and marketplace-api in `MODE=both` with `IDENTITY_PROVIDER=cognito`, `AUTHZ_BACKEND=postgres`, `AUTH_ROUTES_ENABLED=true`. The AWS SDK reaches cognito-local through `AWS_ENDPOINT_URL_COGNITO_IDENTITY_PROVIDER` (no app code change expected; if the SDK does not honour it, add an explicit optional `COGNITO_ENDPOINT` override in the two places Cognito clients are built). Admin specs mint seller sessions through marketplace-api's `POST /internal/mint-session`; onboarding and storefront specs drive the real signup flow, which now creates Cognito (cognito-local) users.

**Spec:** owner decision in chat 2026-12-07: option A (local Cognito stand-in), then delete the GKE-era services.

## Global Constraints

- No AI attribution in commits.
- Keep every currently-gated e2e test passing (admin 10, storefront 2, onboarding 21 passed / 5 skipped, runnable 5) unless a test only exercised Zitadel/auth-bff behaviour that no longer exists; any dropped or changed count is listed in the PR with the reason.
- cognito-local differs from Cognito: a wrong password returns `InvalidPasswordException` (Cognito: `NotAuthorizedException`) and a disabled user can still sign in. Do not write e2e tests for wrong-password or disabled-account behaviour; Go unit tests cover those.
- No secrets in compose files beyond the local dev values already used there.

## Verified facts (spike, 2026-12-07)

cognito-local (image digest `sha256:a5ad30d01da5016a38535a717f6e1642d1b37f886a7b17e90b67f6e5ad134831`) passed: AdminCreateUser (SUPPRESS), AdminSetUserPassword (permanent → CONFIRMED), AdminGetUser by email and by sub, InitiateAuth USER_PASSWORD_AUTH (tokens; NEW_PASSWORD_REQUIRED for temp passwords), SignUp (→ UNCONFIRMED), ConfirmSignUp (code printed in the container log), ForgotPassword, ConfirmForgotPassword, AdminDisableUser (reflected in Enabled), AdminDeleteUser, UserNotFoundException, UsernameExistsException. Pools must use `--username-attributes email` and clients `ALLOW_USER_PASSWORD_AUTH`.

---

### Task 1: local stack on Cognito

- Replace Zitadel, OpenFGA, platform-api and auth-bff services in `infra/dev/docker-compose.yml` with `cognito-local` plus a one-shot init that creates the Sellers and Shoppers pools and clients (deterministic ids: either a pre-seeded cognito-local data dir, or an init script that writes the created ids to `infra/dev/.env.cognito` the way `zitadel-bootstrap.py` wrote `.env.zitadel`). marketplace-api runs both migration sets (`migrate up`, `platform-migrate up`) and `platform-seed`.
- Signup emails (verification codes / magic links) must remain readable by tests: keep the existing test endpoint `GET /api/v1/test/verification/latest` (now under marketplace-api's platform routes, `internal/platform/test/handler.go`) enabled in the local stack; for Cognito's own codes (shopper sign-up), read them from the cognito-local container log or prefer flows that don't need them.
- `Makefile`: `make dev` / `make dev-min` bring up the new stack; remove `dev-zitadel` and `dev-secrets` (GCP).
- Verify: `docker compose up` → marketplace-api `/health` 200 on the admin and storefront ports, a seller can be provisioned through onboarding (Cognito user exists in cognito-local, CONFIRMED), and `POST /auth/login` with that password returns a session.

### Task 2: specs and workflows

- `apps/admin/tests/e2e/helpers.ts`: `signInAsOwner` uses marketplace-api for the tenant lookup (`/platform/internal/...`), the membership poll, and `/internal/mint-session`; drop OpenFGA writes (`writeFgaTuples`) in favour of whatever the Postgres-roles path needs (onboarding already writes `tenant_members`). `apps/storefront/tests/e2e/helpers.ts` likewise.
- Apps are built with `NEXT_PUBLIC_AUTH_PROVIDER=cognito` and URLs pointing at marketplace-api (no AUTH_BFF_URL / PLATFORM_API_URL to separate services; where the apps still read those names, point them at marketplace-api as infra/aws does).
- Update `e2e-admin.yml`, `e2e-storefront.yml`, `e2e-onboarding.yml` (stack bring-up, health waits, env, path filters) and keep their pass-count gates (adjusted only with reasons).
- If cheap, re-enable admin `sign-in.spec.ts` (real form, password sign-in) — it now works on Cognito.

### Task 3: delete the GKE-era services

- Delete `services/auth-bff`, `services/platform-api`, Zitadel bootstrap (`infra/dev/zitadel-bootstrap.py`), OpenFGA dev assets, and their entries in `go.work`, `Makefile`, `package.json` filters, `.github/workflows/ci.yml` matrix, `.github/ci/container-images.json`, `.github/scripts/test-ci-contract.py` (keep its assertions meaningful), env examples and docs that describe running them.
- Leave the apps' Zitadel code paths for a separate cleanup unless trivially dead; this task removes services and infra, not app code.
- Verify: CI contract test, `go build ./...` in the workspace, admin/storefront/onboarding typecheck and unit tests, actionlint.
