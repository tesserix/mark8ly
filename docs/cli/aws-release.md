# Browser CLI login on AWS

The older checkout's GIP browser flow and GKE gateway plan are superseded by this release. Production was verified on AWS account `838547582458`, region `ap-south-1`; development is account `737498657979`. Public admin responses carry CloudFront/Lambda headers. The active GKE deployments are the previous stack and must not be used to release this feature.

## Request flow and authorization

1. The CLI derives the canonical admin and store slug, checks server support, creates an ephemeral RSA key and one-use random state, and listens only on literal `127.0.0.1`.
2. `/cli/login` uses the current Cognito-backed browser login, including its email/authenticator challenges and Google redirect. It may reuse a completed browser session. No grant is issued while simply rendering the page or checking access.
3. Explicit Connect CLI approval revalidates the session and requested store via the existing staff-protected admin stores endpoint. A grant seals the parent session, selected store, user/tenant, canonical audience and one-hour expiry with AES-GCM and dedicated protocol AAD using the existing server-side session key. No new secrets are created.
4. Browser WebCrypto encrypts that grant to the CLI's temporary public key. The loopback receiver checks exact Origin/Host, state, target, expiry and single use, then verifies context/store via the API bridge before saving locally.
5. The read-only `/api/cli/[...path]` bridge accepts only CLI bearer grants. Browser cookies and identity headers cannot authenticate it. It revalidates the parent session, identity/tenant binding and current store list on every request, and restricts requests to the bound store and supported read families. It sends only verified identity headers and the existing internal secret to the IAM-signed admin backend; per-resource permissions still run there. Redirects and identity query overrides are rejected. Internal credentials and upstream error bodies are never returned.

The bridge has no write handler. It is uncached and runs only on canonical admin hosts. Only `/cli/login` permits form submission to the loopback callback. The ordinary nonce CSP and sign-in behavior remain in place elsewhere. The grant is not independently revocable: logout removes the local copy, and membership/parent expiry and the one-hour deadline bound its use.

## Release procedure

No Go API, gateway, database schema or infrastructure change is required for this adaptation. Use the owning AWS workflow:

1. Run focused unit/contract/browser tests, CLI race/vet/build/lint and admin typecheck/lint/build locally.
2. Commit the scoped source on current main. CI must pass for that exact source; `Deploy (AWS)` then deploys development and records `deployed/development` only after its service checks pass.
3. Validate the development connection page protocol header, unauthenticated CLI context 401, read-only rejection and canonical-host restriction. Authenticated real-user acceptance remains separate from synthetic browser tests.
4. Dispatch `Promote to production` for that exact tested SHA. It verifies the commit ran on development and presents the changes before the production environment gate.
5. The configured production reviewer is `mahesh-sangawar`. Preserve this GitHub approval boundary; task authorization does not bypass it. Production credentials available locally are read-only.
6. After approval and a successful workflow, check the public production routes and the user's original login command. Do not claim production sign-in acceptance without the user's actual sign-in.

The standard deployment workflow runs existing migration tasks even when there is no schema delta. This feature adds none. Stop on a failed CI, unsafe SST diff or deployment/service check. Do not weaken deployment guards, force a production update using another identity, alter DNS or deploy the retired GKE charts as a workaround.
