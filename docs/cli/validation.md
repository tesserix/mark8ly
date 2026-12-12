> Historical GIP/GKE implementation notes. The current release uses AWS/Cognito and a store-bound CLI grant. See [AWS release notes](aws-release.md) and the [current CLI guide](../../cli/README.md).

# Validation evidence

## Current automatic browser login — 2026-12-10

The default CLI token prompt has been replaced. `login ADMIN_URL` opens browser sign-in, receives an encrypted token automatically after verification/approval, and validates API identity/store access before saving it. No commit, push, production deployment or live account mutation was performed.

| Check | Result |
|---|---|
| `make cli-smoke cli-check` | PASS: compiled binary journeys, actual TypeScript WebCrypto-to-Go handoff, Go race suite, vet and build. |
| CLI `golangci-lint run ./...` | PASS: 0 issues. |
| Admin lint script | Runs a pre-existing echo stub; it does not perform lint validation. Typecheck/build and focused tests were run separately. |
| Focused admin authentication tests (six files) | PASS: 42 tests covering browser request validation/encryption, access matching/failure, sign-in continuation, MFA/email gating, approval/cancel, hydration/POST safety, canonical routing and CSP. |
| Admin `tsc --noEmit` and `next build` | PASS, including the new dynamic `/cli/login` route. |
| Real Chromium browser journeys on local HTTPS | PASS: password-only, authenticator and email-code paths, automatic token return, complete callback response and persisted authorized CLI context. GIP/session/API decisions use synthetic fixtures. |
| Full admin Vitest suite | FAIL outside the focused authentication checks, including existing subscription fixtures, dashboard/component and alias/test-environment failures. Two unchanged failing files were rerun using the original Vitest config: 17 failures reproduced. Those files were preserved. |

Regression evidence: initial browser helpers were missing; the request/crypto/access tests failed before implementation. The real browser initially sent `Origin: null` under `no-referrer`, so callbacks were correctly refused; the dedicated page now uses `origin` while omitting the query-bearing referrer URL. A callback shutdown race was reproduced and corrected with bounded graceful shutdown. Server HTML lacked disabled controls/POST and the regression test failed before the hydration/POST guard was added. A cancellation test failed because the page incorrectly reported a completed connection; it now reports cancellation without a credential.

A temporary HTTPS reverse-proxy harness did not hydrate the dev page reliably. Final browser acceptance uses Next's native HTTPS server and an ephemeral test certificate. The package-matched browser download stalled and was stopped; the tests ran against the installed Chromium executable selected explicitly. See [local reproduction commands and limits](local-testing.md).

These checks do not establish live GIP signatures, actual MFA-code validity, OpenFGA/DB behavior or production routing. The live admin and CLI API must be updated before `wear-your-art-admin.mark8ly.com` supports this flow. Refresh, separate delegated grants, cross-tenant selection and setup writes remain pending.

## Deployment availability regression — 2026-12-10

Live read-only probes returned 404 for `https://admin.mark8ly.com/cli/login` and `https://api.mark8ly.com/api/v1/cli/context`. The screenshot's login redirect therefore targets an older deployment. The rebuilt CLI now checks compatibility before creating a callback or opening a browser for managed origins. No credentials are sent. Explicit login-origin overrides skip only this availability check.

The availability tests first failed with `undefined: checkBrowserSupport`; they now pass for a supported deployment, missing admin/API, incompatible protocol and refused redirect. The Next protocol-header assertion failed before the header was added and now passes. `make cli-build cli-smoke cli-check`, CLI `golangci-lint run ./...`, 42 focused admin tests, admin typecheck/production build and all three Chromium HTTPS journeys passed again. The rebuilt normal live login exits 5 with `browser_login_unavailable` before launching the browser.

Gateway source inspection also found that `/api/v1/cli/context` currently falls through to the storefront engine. See [the exact release requirements](deployment.md). No infrastructure edits, commits, pushes or deployments were performed.

## Earlier bootstrap implementation and validation history

Local validation on 2026-12-10. No commits, pushes, deployment, cloud changes, database migrations or live tenant/provider operations were performed.

| Command / check | Result |
|---|---|
| Initial `go test ./services/marketplace-api/internal/handlers/admin -run TestCLIContext -count=1` before implementation | RED: `undefined: RegisterCLIContext`; after implementation the two initial tests passed. |
| Initial `(cd cli && GOWORK=off go test ./...)` before implementation | RED: `undefined: Run`; initial login test then passed after implementation and correcting the fixture to create its own private credential directory. The security check was retained. |
| `TestCustomAdminDomainMustMatchAuthorizedStoreIDAndSlug` before store-ID binding | RED: a resolver response with a foreign store ID and matching slug was accepted. The implementation now requires both store ID and slug; the test passes. |
| Initial discovery test before implementation | RED: `unknown command`; verified-store discovery now passes and persists no token. |
| `make cli-check` | PASS: CLI race tests, `go vet ./...`, `go build ./...`. |
| `(cd cli && GOWORK=off golangci-lint run ./...)` | PASS after fixing findings in new code. |
| `go test -race ./services/marketplace-api/internal/handlers/admin ./services/marketplace-api/internal/auth ./services/marketplace-api/internal/authz` | PASS: 192 test/subtest results reported across three packages. Includes existing admin route-parity coverage and new context authentication/membership tests. |
| `go vet ./services/marketplace-api/internal/handlers/admin ./services/marketplace-api/internal/auth ./services/marketplace-api/internal/authz` | PASS. |
| `go build ./services/marketplace-api/cmd/marketplace-api` | BLOCKED by pre-existing untracked `internal/handlers/storefront/cart_holds.go:14`, which imports missing `github.com/mark8ly/marketplace-api/internal/inventory`. This file was present before this task and was preserved. Full binary acceptance is unverified. |
| `go vet ... ./services/marketplace-api/cmd/marketplace-api` including the binary | Same missing `internal/inventory` blocker. Focused affected-package vet passes separately. |
| `(cd services/marketplace-api && golangci-lint run ./internal/handlers/admin ./internal/auth ./internal/authz)` | FAIL: 18 existing findings in account, app-credentials, CSV-import, setup-progress, route-parity, break-glass, errors and customer DTO files. No finding was in the new CLI context files. These unrelated files were preserved. |
| `go vet ./scripts/admin-api-inventory/main.go` | PASS. |
| `make admin-api-inventory` | PASS: 496 Go route declarations; deterministic Markdown/JSON source index. |
| `make cli-build`, compiled `help`, compiled `auth status` with no session | PASS: binary builds, help emits JSON, absent credentials emit JSON `not_logged_in` and exit 3. |
| Formatting, `git diff --check`, inventory source-line/link checks | PASS at final review; all created/edited Go code is gofmt formatted. |

CLI HTTP fixtures use synthetic tokens and controlled local servers. Backend context tests exercise real Gin middleware and the FGA/verifier test doubles; they do not prove deployed GIP signature verification, live FGA behavior or production routing. The custom-domain fixture matches the existing resolver's `store_id`/`slug` contract. No real credentials were used or stored by tests.

Covered adverse cases include missing/expired bearer tokens, absent tenant claim, viewer/removed membership, FGA dependency outage, spoofed identity headers, foreign store selection, changed tenant, rejected custom-domain ownership, insecure origins, redirects, failed login preserving existing credentials, storage permissions/symlinks, path traversal and identity overrides. Read transport returns structured errors rather than echoing upstream error bodies.

Not verified: ordinary browser login/MFA/consent, server deployment/edge routing for `/api/v1/cli/context`, real-user sign-in, custom-domain takeover in a deployed environment, native OS-vault storage, token refresh/revocation, multi-tenant switching, setup/apply or domain writes. These are explicitly tracked in [the delivery plan](design.md), not represented as completed behavior.

## Compiled-binary follow-up

On 2026-12-10, the CLI was rebuilt locally and exercised as separate OS processes against an isolated loopback HTTP fixture. `make cli-smoke` passed with test caching disabled. It verifies discovery, login/custom-domain binding, actual credential persistence and permissions, store selection, scoped product reads, path rejection, seven HTTP error mappings, changed tenant, rejected membership/expiry, removed-store recovery, unavailable API and local logout. Tokens are passed through stdin and checked for absence in stdout/stderr. The fixture contains synthetic identities and is not a live GIP/FGA integration.

`make cli-check` and `(cd cli && GOWORK=off golangci-lint run ./...)` passed with the new process-level test included. The built artifact is `cli/bin/mark8ly` for macOS ARM64. No production implementation changes were needed for this follow-up. The new test is reusable and is part of the normal CLI test suite; details and reproduction commands are in [the local testing guide](local-testing.md).

## Simplified login follow-up

URL-driven login and short commands were developed with focused failing tests first: the initial short login returned `unknown command`, and missing noninteractive token input initially returned the old generic usage error. Both now pass. Known platform hosts infer the API origin and store slug, custom-domain selection is resolved through an explicitly pinned API, and unknown/UAT environments require an explicit origin. `status`, `stores`, `use`, `get` and `logout` aliases reuse the existing authorization and transport logic.

Interactive token input now uses pinned `golang.org/x/term` with echo disabled. A manual pseudo-terminal check using synthetic input confirmed the token was not echoed; the intentionally closed loopback endpoint returned the expected network error. The updated compiled-binary journey, full CLI race suite, vet/build and CLI lint passed. Real browser/GIP/FGA login and setup writes remain unverified/unimplemented as recorded above.
