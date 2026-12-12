> Historical GIP/GKE implementation notes. The current release uses AWS/Cognito and a store-bound CLI grant. See [AWS release notes](aws-release.md) and the [current CLI guide](../../cli/README.md).

# Mark8ly CLI design and delivery plan

The goal is a tenant-aware CLI that can configure and operate a store under a user's explicitly granted permissions. See [the UI/API task matrix and findings](admin-review.md), [route inventory](api-inventory.md), and [initial CLI usage](../../cli/README.md).

## What this change implements

- A standalone Go CLI and `login ADMIN_URL` that opens the environment's canonical admin browser page automatically.
- `/cli/login` on the admin app, reusing its password/social sign-in, authenticator challenge and email-code verification. A completed browser session and matching verified GIP identity/tenant/store are checked before explicit connection approval.
- A temporary literal-loopback listener, random login state and ephemeral RSA key. The browser uses RSA-OAEP/SHA-256 plus AES-GCM to return an encrypted ID token, bound to the requested admin URL, state and a short response expiry. Tokens stay out of URLs. The listener checks exact Origin/Host and one-time use, then shuts down gracefully.
- Current API identity/store checks again in the CLI before atomic private credential storage. The CLI does not export browser cookies or refresh tokens.
- `status`, `stores`, `use`, `get`, `logout`; original advanced forms and explicit `--token-stdin` import remain supported. Default login never asks for a pasted token.
- `/api/v1/cli/context` with existing bearer verification, a nonempty tenant, rate limiting and current FGA staff checks. Existing mobile endpoints continue to own domain authorization.
- Local compiled-binary checks, TypeScript/Go crypto compatibility tests and three real Chromium HTTPS journeys using controlled identity/API fixtures.

This is a browser handoff of the existing short-lived GIP bearer credential. It is not a new scoped/revocable OAuth grant. Automatic refresh, native credential-vault storage, remote device authorization, cross-tenant switching and setup/domain writes are still pending. The browser and CLI must run on the same computer for this loopback flow. Production admin/API deployment is required and was not performed here.

## How the CLI identifies the admin site

1. Choose a trusted API origin from the fixed Mark8ly platform-host mapping, or pin it explicitly for development/custom/UAT environments (production matches `packages/mobile-shared/config/env.ts`). Never take a token destination from an untrusted project file, redirect or discovered merchant URL.
2. Authenticate that API request. The server chooses the workspace tenant from verified identity claims and confirms live FGA staff membership. The client never decodes JWT claims as authority and never sets `X-User-Id`, `X-Tenant-Id` or an internal secret.
3. Fetch the server-authorized stores list. Require the user's explicit store slug or ID. Multiple stores never mean "choose the first". This selects a store inside the server-selected tenant, not another tenant.
4. Derive a platform admin URL hint for the selected slug on the known production/development API origin. A supplied platform URL must contain the selected slug. For `admin.<merchant-domain>`, resolve the merchant domain through the pinned API's existing verified-domain resolver and require the same selected slug. No token is sent to the merchant host.
5. Treat that URL as navigation metadata. API authorization remains the verified tenant plus store ownership and FGA. Existing custom-domain takeover redirects are browser behavior; the initial CLI does not claim to discover the current canonical domain automatically. Status revalidates membership/store, not the cached admin-domain metadata.
6. When the token's tenant is unsuitable, stop. Current bearer auth chooses the first tenant claim. Do not invent a tenant-header override. The next phase must support tenant selection in an authenticated browser grant and return the authoritative current admin origin from the server.

For a final flow, add authenticated server-owned discovery returning the tenant/store, canonical admin origin, environment, enabled operations and the user's grant. Resolve verified custom-domain takeover on the server. Reject stale/deleted stores and nonmember targets before issuing a grant. A custom admin site must never be treated as the identity provider merely because it has an `admin.` prefix.

## Future delegated grants and remote device authorization

The local browser handoff described above is implemented now; [the testing guide](local-testing.md) records its exact behavior. For remote/headless authorization and a separately scoped grant, use an opaque, single-use device authorization flow suitable for interactive terminals and headless automation. GIP does not supply this application delegation contract today; it belongs in auth-BFF with a shared grant validator at the CLI gateway. Reuse the existing browser login, device OTP/MFA and FGA owners. Do not implement a second password collector in the CLI.

Proposed contracts (not existing endpoints):

| Endpoint | Caller | Behavior |
|---|---|---|
| `POST /auth/cli/device` | CLI, unauthenticated + throttled | Takes client label, PKCE S256 challenge, requested operations and optional store hint; returns opaque device code, human code, trusted verification URI, expiry and minimum polling interval. Hints do not establish authority. |
| Browser `/cli/authorize` + CSRF-protected approval POST | Signed-in browser | Uses existing session and required MFA/step-up; lists actual memberships/stores; shows environment, store, CLI/client label, exact operations and grant lifetime. Approve/deny is explicit. |
| `POST /auth/cli/token` | CLI, device code + PKCE verifier | Pending/slow-down/denied/expired or a single-use token exchange. Validate original challenge, approved user/tenant/store, permissions and expiry. Atomically consume code; no replay. |
| `POST /auth/cli/refresh` | CLI refresh credential | Rotate refresh token atomically; detect replay, recheck session/identity validity, membership, grant status and entitlements. Never broaden approved scope. |
| `DELETE /auth/cli/grants/:id` | Human session or current grant owner | Revoke a named grant. Browser lists devices/grants and last use. Access tokens need a documented revocation delay or online check. |
| `GET /api/v1/cli/context` (evolved) | Delegated credential | Return verified user/tenant/store, current role, approved permissions, canonical admin origin, expiry and capability availability. No secrets. |

Device/user codes need cryptographic randomness, short expiry, hashed storage, per-IP/client/user rate limits, bounded polling and attempt limits. Browser approval requires CSRF protection and must display scope before approval; merely being signed in does not consent. Tie code redemption to PKCE; never return a credential to a caller-supplied URL. A future loopback alternative must bind an exact literal loopback address, random port/state and PKCE; do not mix browser session cookies with CLI credentials.

Persistent grant/code state needs schema work in the owning infrastructure repository under the existing schema policy; no new SQL files belong here. Do not use process-local maps for production codes. Use an atomic consume/rotation operation in the existing supported shared store. Hash bearer refresh/device secrets; keep encryption/signing keys server-side and use separate token purposes/audiences. Issue bounded access lifetimes and explicitly defined refresh/absolute expiry. Final lifetimes need a product/security decision, not an undocumented indefinite default.

The CLI polls at the supplied interval, observes slow-down and expiry, supports cancellation, and never keeps polling after a denied request. Headless use prints the verification URI and human code, not the device secret. Browser sign-in preserves the user's existing MFA and SSO policy. Emergency break-glass is excluded from delegation.

## Authorization model

Effective permission is the intersection of approved grant operations, current FGA permission, tenant/store ownership, subscription/plan capability, required authentication assurance and the operation's legal transition. Check it at the server on every operation. Client checks improve feedback but cannot grant authority.

Define the operation registry once at the gateway, using existing handler policy owners. Return capabilities to the CLI from that registry; do not copy role names into CLI `if admin` checks. Separate `catalog:read/write`, `branding:read/write`, `settings:read/write`, `domains:read/write`, `team:read/write`, sensitive customer reads, messaging, financial actions and credential management. Existing enterprise API-key scopes are too narrow and dormant; do not silently reinterpret them as CLI grants.

The new gateway should reuse shared admin registration/handlers rather than create a third copied route table. Before refactoring, map all callers and test web/mobile/CLI policy parity, including deliberate exceptions. It must preserve subscription read-only behavior, resource-level ownership and named approval rules. Platform-only store/team/general-settings operations require explicit authenticated adapters; never proxy arbitrary internal paths or caller-supplied UIDs. Stream, upload and Otto endpoints need their own audience and ticket contracts.

## Agent and command contract

- JSON is the default for every implemented command, including help. Browser login prints progress and its public sign-in URL on stderr; explicit token-stdin operation has no interactive prompt. Successful data goes to stdout; structured failures to stderr. No progress text contaminates stdout. Agents can use shell execution and JSON parsing without browser automation.
- Persist the exact API origin and selected verified identity/store. Changing origin requires login again. No implicit tenant/store fallback if the active context disappears.
- Future typed commands expose discoverable input schemas, examples, pagination/cursors, sensitive-field rules and capability checks. Generate schemas from canonical server DTOs/OpenAPI once that source exists; a hand-copied catalog is not a lasting contract.
- `setup plan --file store.json` should validate without writes, read actual state, show ordered changes, permission requirements and external/manual steps. It must fail clearly on unsupported or forbidden operations. `setup apply` consumes an explicit plan and records outcomes; no "success" while steps remain pending.
- Separate read/draft configuration from publishing, customer messaging, purchases, refunds, domain deletion, identity/role changes, legal attestations and store/account deletion. Granting login access is not blanket authorization for those effects.
- Use server-supported idempotency for writes. Do not invent an `Idempotency-Key` promise on handlers that do not support it. On timeout, report an unknown result and reconcile by operation identity; do not blindly repeat a write.
- Stream downloads to explicitly named files, protect PII exports, upload signed URLs without logging them, and report partial import/job results. No generic arbitrary-URL fetch with credentials.

## Delivery sequence and acceptance

| Phase | Deliverable | Acceptance evidence |
|---|---|---|
| 0 — this change | Source inventory, task matrix, findings, automatic local browser handoff, auth/context/store selection and JSON reads | Focused Go tests, HTTP-client contract tests, race detector, vet/build; no claim of deployed acceptance |
| 1 — auth completion | Remote device consent, persisted scoped grants, refresh/revoke, authoritative tenant/admin-site discovery, native credential vault | Pending/denied/expired/replayed code, PKCE mismatch, MFA/device challenge, tenant switching, refresh reuse, revoked membership, audience mismatch and custom-domain takeover tests; real dev sign-in |
| 2 — policy gateway | Shared operation registry and bearer/delegation transport; resolve subscription/assurance gaps and identity-string key bug | Role × tenant × store × grant × plan denial matrix, policy parity and inactive-store tests; internal APIs remain unreachable to CLI |
| 3 — store setup | `setup plan/apply`, stores/general settings, branding, categories/products, pages/media, providers, domains, team | Fresh authorized development store configured from a fixture; partial provider/job failure and interrupted upload recovery; inspect actual persisted state and storefront |
| 4 — operations | Orders/shipments/returns, customers, marketing, notifications, audit/support, billing handoffs and app workflows | Idempotency/unknown outcomes, financial and external-send approval, PII controls, contract fixtures and representative critical end-to-end journeys |
| 5 — distribution | Signed/checksummed versioned binaries, supported OS credential stores, release pipeline and compatibility policy | Clean install/upgrade, no-secret diagnostics, credential migration/revoke, supported server-version compatibility; infrastructure-owned gateway routing |

Do not deploy a broad CLI gateway just to make route coverage appear complete. Phase 0 does not enable writes, deploy the context route, change existing permissions, fix the unrelated findings, or provision cloud resources.
