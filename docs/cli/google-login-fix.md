# Google sign-in continuation fix

The connection page could continue displaying its initial signed-out form after the server returned a verified store. `useState(initialStore)` copied the initial server result once and ignored subsequent server revalidation. The page now uses fresh server authorization until an explicit client authorization result overrides it; a new CLI request also gets fresh component state.

Two related failures were reproduced and fixed:

- After a Google redirect, approval and verification controls could be used before hydration. Approval clicks were lost, and typed verification codes could be reset, leaving Verify and continue disabled. Shared hydration gating keeps controls disabled until their handlers are ready.
- A multi-tenant Google sign-in treated the canonical CLI return URL as ordinary dashboard navigation, diverting to the tenant picker and losing the CLI request. Only a validated same-origin CLI connection now takes precedence. Verification challenges retain that exact return URL. The target store is still authorized before any grant is issued; no tenant or permission is inferred from the URL.

Store-check failures now show an error instead of silently presenting the login form without explanation.

## Evidence

Failing tests first reproduced stale server-prop handling, enabled server-rendered controls, dropped multi-tenant CLI return URLs, and the missing access-error message. Those regressions now pass. A real local Next app and compiled CLI complete six browser journeys: password or Google redirect, each with no challenge, authenticator verification or email verification. Google journeys include multiple memberships. Identity-provider/session/API decisions use controlled synthetic fixtures; this does not establish a real Google-account production sign-in.

Local checks: all 1,606 admin tests, admin typecheck, production build, and workspace ESLint passed (18 existing unused-directive warnings, zero errors). The six browser journeys passed. The new browser journey job also runs in CLI CI for admin changes, without production credentials. No database schema, secret, IAM or CLI protocol changes are required.

Production release still uses the existing CI, development acceptance and named production-reviewer gates. After rollout, start a fresh CLI login; previous connection requests may have expired. Real-user acceptance requires Google sign-in, optional verification, Connect CLI, then a successful CLI status and product read.

## Release security gate

The first PR run passed the hosted six-journey browser job, but Go dependency audits blocked release on GO-2026-7052 in the existing Go 1.26.11 / x/net 0.62.0 baseline. The release therefore updates the pinned CI/deployment/workspace toolchain to Go 1.26.12, the CLI minimum toolchain to 1.26.12, and both backend modules to x/net 0.64.0 with its required x/* versions. The vulnerability gate remains enforced. The platformauth module's patched race tests, vet, build and govulncheck passed with zero reachable vulnerabilities; backend checks are recorded separately when complete.

The backend's full race suite, vet, build and govulncheck subsequently completed successfully under Go 1.26.12. Both backend modules report zero reachable vulnerabilities. The updated source and release checks are tracked in PR https://github.com/tesserix/mark8ly/pull/1258. The compiled local CLI was rebuilt with the patched toolchain as well.
