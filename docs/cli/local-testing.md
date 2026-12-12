> Historical GIP/GKE implementation notes. The current release uses AWS/Cognito and a store-bound CLI grant. See [AWS release notes](aws-release.md) and the [current CLI guide](../../cli/README.md).

# Local CLI build and browser login tests

Validated locally on 2026-12-10 on macOS ARM64 using Go 1.27.4 and Node 26.14.0. The current implementation opens browser sign-in and receives the token automatically. Older validation entries describing a manual token prompt refer to the superseded bootstrap version.

## Quick commands

From the repository root:

```sh
make cli-build
./cli/bin/mark8ly help
make cli-smoke
make cli-check
make cli-browser-test
```

`cli/bin/mark8ly` is the built executable. It is ignored by Git and requires no global installation. To use a running compatible environment:

```sh
./cli/bin/mark8ly login https://wear-your-art-admin.mark8ly.com
./cli/bin/mark8ly status
./cli/bin/mark8ly stores
./cli/bin/mark8ly get 'products?limit=2'
./cli/bin/mark8ly logout
```

The first command opens the canonical browser sign-in page. Sign in, finish any requested verification and click **Connect CLI**. No token paste is required. The live admin/API must be updated and routed for this flow; no deployment was performed during local testing.

## CLI process and transport checks

`make cli-smoke` rebuilds and executes the binary against temporary HTTP fixtures. It uses synthetic credentials, OS-assigned loopback ports and a separate temporary `MARK8LY_CONFIG_DIR` for each journey. Your real saved login is untouched. Tests close their listeners and remove their own temporary credential files.

The process journey checks help, discovery, foreign-store refusal, login/custom-domain binding, persisted 0700/0600 permissions, status, store listing/switching, scoped product reads with query preservation, traversal/tenant-override rejection, HTTP 401/402/403/404/409/429/500 mapping, identity changes, removed membership, expiry, removed-store recovery, network failure and logout. It asserts that identity headers/internal secrets are absent and tokens never appear in either output stream, including backend error responses containing a token field.

A separate binary test starts browser-mode login with `--no-browser` and no token stdin. Node runs the actual `cli-browser-crypto.ts` code with WebCrypto, encrypts a synthetic token to the CLI's generated key and submits the response to its real listener. The CLI decrypts it, checks the API identity/store, and persists its validated session. This tests TypeScript/Go protocol compatibility without replacing encryption with a mock.

The Go command suite additionally checks wrong callback origin/state, replay refusal, cancellation, credential storage/symlink restrictions, custom-domain ID mismatches and encoded traversal. `make cli-check` includes these tests with the race detector, Go vet and a build. CLI lint is `(cd cli && GOWORK=off golangci-lint run ./...)`.

## Real browser test

Install repository npm dependencies using the existing authenticated package setup. Then install a matching Playwright browser if needed:

```sh
./node_modules/.bin/playwright install chromium --only-shell
make cli-browser-test
```

The browser target builds the CLI, starts the actual Next.js admin app over local HTTPS using a temporary OpenSSL-generated certificate, and starts an HTTP fixture for GIP-session/API contracts. It does not start Docker or a database and does not use production credentials. The browser intercepts the external GIP sign-in request with a synthetic token; full-session and verification responses come from the fixture.

The Playwright configuration uses one worker and zero retries. It exercises:

1. Password sign-in, explicit store approval, encrypted return to the CLI and saved authorized context.
2. Authenticator MFA: no connection button or token return until verification completes.
3. Email-code verification: no connection button or token return until verification completes.

All three journeys use HTTPS for the admin page and HTTP for the literal `127.0.0.1` callback, matching the production protocol transition. They assert the callback's exact Origin header, the success page, CLI exit 0, the selected user/tenant/store and absence of tokens in browser URLs or CLI output. Each test owns its browser context and credential directory. Certificates, fixture services and the test admin process are cleaned up.

The local run used the already installed Chromium headless shell selected with `MARK8LY_CHROMIUM_PATH`; the download of the package-matched browser stalled during setup and was stopped. To reuse an existing browser:

```sh
MARK8LY_CHROMIUM_PATH=/absolute/path/to/chrome-headless-shell make cli-browser-test
```

This override affects tests only. Normal CLI login opens the operating system's default browser using `open`, `xdg-open` or the Windows URL handler.

Observed browser result:

```text
✓ browser sign-in returns the token to the CLI after none verification over HTTPS
✓ browser sign-in returns the token to the CLI after totp verification over HTTPS
✓ browser sign-in returns the token to the CLI after email verification over HTTPS
3 passed
```

## Bugs found during verification

The first browser run exposed a real referrer-policy issue: `no-referrer` caused browser form callbacks to carry `Origin: null`. The CLI correctly refused them. The dedicated login page now uses `Referrer-Policy: origin`, which preserves the exact Origin check and omits the query-bearing referrer URL. Only `/cli/login` receives the loopback form-action allowance; other pages keep the existing policy.

The browser run also caught premature listener shutdown after token receipt. The CLI now performs bounded graceful HTTP shutdown so the browser can receive its complete response. Cancellation returns a distinct cancelled page and never returns a credential.

Server-rendered sign-in controls now stay disabled until hydration, and forms explicitly use POST. A regression test first demonstrated the missing guard. This prevents an early/native submission from placing credentials in a GET URL. The temporary HTTPS reverse-proxy test harness exposed this edge case; final HTTPS acceptance uses Next's native HTTPS server.

## Scope and limits

The tested browser app, server actions, browser crypto, loopback listener, CLI binary and filesystem state are real. Identity signature checks, MFA-code validity and membership decisions are fixture responses in these tests. They do not prove live GIP/OpenFGA integration, production routing or successful login to the real Wear Your Art store.

The full admin production build and focused authentication tests pass. The repository-wide admin suite reports failures outside this change, including older subscription request fixtures and dashboard/component tests; 17 failures were reproduced using the original Vitest configuration in two unchanged test files. See [the validation record](validation.md). Those tests were not skipped or weakened.

Automatic refresh, a separate scoped/revocable CLI grant, cross-tenant selection and store-setup writes remain pending. Browser and CLI must run on the same machine for this loopback flow; remote device authorization is a future flow. Account tokens still expire normally, so run `login` again when required.

## Artifact fingerprint

The local `cli/bin/mark8ly` is a macOS ARM64 executable. Its recorded SHA-256 is:

```text
190f48e3f0ef3616817ed487a60002e9b3bfbc7fd914509f331cadd6824a1ed7
```

Recompute after rebuilding:

```sh
file cli/bin/mark8ly
shasum -a 256 cli/bin/mark8ly
```

This is a local fingerprint, not a signed release checksum.
