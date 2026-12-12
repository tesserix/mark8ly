# AWS CLI validation record — 2026-12-10

The release source is in the isolated sibling checkout `../mark8ly-cli-release`, based on current AWS/Cognito main. The original checkout and unrelated checkout/cart work were preserved. Its local CLI source and binary were updated to the AWS bridge contract.

Executed locally:

| Command / journey | Observed result |
|---|---|
| `make cli-smoke cli-check` | Compiled CLI journeys, TypeScript WebCrypto/Go compatibility, Go race tests, vet and build passed. |
| CLI `GOWORK=off golangci-lint run ./...` | 0 issues. |
| Admin `check-types` and production `build` | Passed; build includes `/cli/login` and `/api/cli/[...path]`. |
| Admin ESLint from its workspace | 0 errors; 18 existing unused-directive warnings. A separate incorrect root-level invocation scanned generated `.next` files and failed; the workspace invocation excludes those artifacts. |
| Full admin Vitest suite | 194 files, 1,593 tests passed. |
| Focused auth/CLI/CSP tests | 39 tests passed. |
| Actual Next app + Chromium + compiled CLI, isolated loopback | Password, authenticator and email-code journeys passed. Context/store verification and encrypted grant persistence use the actual bridge. Identity-provider/session/API decisions are synthetic. |
| Live-like header probes in browser suite | Connection protocol header 1; missing bearer returns 401; CLI route on tenant host returns 404. |
| Onboarding credential-hygiene policy | 7 checks passed after changing the synthetic browser session from a literal to random per run. |
| Full onboarding unit suite | 189 tests passed. |
| Deployment source guard | 5 tests passed; no deployment guard was weakened. |

The browser test initially failed on the email-code field because the current UI labels it **Sign-in code** rather than **Verification code**; using the correct accessible label passed all journeys. Hosted CI later rejected a literal synthetic session fixture under the existing credential-hygiene policy. PR [#1252](https://github.com/tesserix/mark8ly/pull/1252) makes that fixture random without weakening the policy.

Hosted CLI CI passed for source `e13991429e8c82bf80cb41a8166760c1b54f491d`. The first source push was accepted with an administrator ruleset bypass; subsequent changes use the required pull-request checks. No production deployment may bypass the CI/development gate or the named production environment reviewer.

Production acceptance and an actual Cognito account sign-in remain pending until the promotion workflow completes and the user signs in. Current workflow status must be checked live; this record does not claim a production deployment.

Local macOS ARM64 CLI SHA-256 after rebuilding in the original checkout:

```text
e3b661fd4580f456ea67dd832382f7a2fb3379a379d2efcf9407aa1e6c58993f
```

A further public CLI regression reproduced AWS development host binding failing with exit 4. The final host check and derived store URL now accept `dev.mark8ly.com`; local CLI race/vet/build, binary smoke tests and golangci-lint passed again. This CLI-only correction does not change the server deployment.

## Deployed development acceptance

[Development run 48508477895](https://github.com/tesserix/mark8ly/actions/runs/48508477895) completed successfully for `0fd451e28df66527b91eb43cf329a0862db186dc`, after exact-source CI passed, SST applied the release, the standard tasks completed, ECS stabilized and shared service checks passed. Live probes confirmed:

- `https://admin.dev.mark8ly.com/cli/login`: 200, protocol header `1`, `Cache-Control: no-store`, `Referrer-Policy: origin`.
- Canonical `/api/cli/context` without a grant: 401, no-store.
- POST to that read endpoint: 405.
- Tenant-host `/api/cli/context`: 404.
- Rebuilt CLI login against the development store URL passed managed preflight and emitted the correct canonical browser connection URL. The probe was cancelled before authentication; exit 3 and no credential persisted.

The first probe harness used buffered `readline` with descriptor-level `select`, which hid the already-buffered URL and timed out. Reading pipe bytes directly verified the CLI behavior; no application change was needed.

PR [#1253](https://github.com/tesserix/mark8ly/pull/1253) passed all required checks and merged the CLI-only development URL correction as `240336109d5bdf961d9bf46415a9587dc16c120d`. It does not change the deployed server source.

Production promotion [48510648767](https://github.com/tesserix/mark8ly/actions/runs/48510648767) was dispatched for tested source `0fd451e28df66527b91eb43cf329a0862db186dc`. Its source eligibility check passed and the production job is waiting for its configured environment reviewer, `mahesh-sangawar`. Production has not been changed by this run.

## Production verification — 2026-12-11

Promotion [48510648767](https://github.com/tesserix/mark8ly/actions/runs/48510648767) completed successfully after the configured reviewer approved it. Live checks against production passed:

| Check | Observed result |
|---|---|
| Canonical `/cli/login` | 200, protocol header `1`, no-store, origin referrer policy and loopback callback form CSP. |
| `/api/cli/context` without a bearer | 401, no-store. |
| Context with an invalid test bearer | 401. |
| POST to context | 405. |
| Tenant-host CLI context | 404. |
| Compiled CLI managed production login | Preflight passed; generated the canonical `/cli/login` URL with admin/callback/key/state metadata. |
| Valid generated connection page | 200, Connect Mark8ly CLI heading and password field; no invalid-request message. |
| Matching-state cancellation to the real loopback listener | 200 cancellation page; CLI exit 3 with `login_denied`; no credential file saved. |

Chrome reached a tab titled Connect Mark8ly CLI, but computer-use access subsequently timed out and reported `noWindowsAvailable`. An extension also opened an unrelated OAuth tab, which was not used. A real account sign-in, grant issuance and authenticated product read are not established by these public-route and cancellation checks. No account passwords or tokens were read, printed or captured.


## Google continuation fix — development page verification

PR [#1258](https://github.com/tesserix/mark8ly/pull/1258) merged as `07cb6a317f0fb48f003d2700ef4216f403f5d619`. Exact-source main CI passed in run `48675247268`. The updated development page was observed during [deployment 48676780994](https://github.com/tesserix/mark8ly/actions/runs/48676780994); final workflow acceptance remains pending at this observation.

`python3 -u /tmp/mark8ly-google-release-probe.py development` passed: managed CLI preflight, valid connection page HTTP 200/protocol 1, new server-rendered hydration guard, real matching-state cancellation HTTP 200, CLI exit 3, no saved credentials. Earlier probes correctly detected the previous page before deployment reached the admin function.

Public development context checks passed: missing/invalid grant 401, POST 405, tenant-host route 404. These checks establish deployed page/API behavior, not real Google-account authentication. Six local and hosted browser journeys cover password/Google with no challenge, TOTP or email challenge using synthetic identity-provider decisions. Production promotion and real-account acceptance remain pending.


Development deployment `48676780994` subsequently completed successfully, including migration/restart and shared-service checks; commit `07cb6a3` has successful `deployed/development` status. Production promotion [48679528719](https://github.com/tesserix/mark8ly/actions/runs/48679528719) passed source eligibility and is waiting for the configured `production` environment reviewer, `mahesh-sangawar`. GitHub reports `current_user_can_approve: false` for the connected account. Production has not yet received this fix. After approval and successful rollout, rerun the production probe and complete a fresh real-user Google sign-in before claiming authenticated acceptance.


## Google continuation fix — production verification

Production promotion [48679528719](https://github.com/tesserix/mark8ly/actions/runs/48679528719) subsequently completed successfully after approval. `python3 -u /tmp/mark8ly-google-release-probe.py production` passed: page 200, protocol 1, new hydration guard present, matching-state real loopback cancellation 200, CLI exit 3, no credential saved. This establishes the deployed fix and public callback behavior; real Google-account grant issuance and authenticated product reads still require a fresh user sign-in.
