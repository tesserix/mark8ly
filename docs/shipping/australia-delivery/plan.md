# Australian delivery integration implementation plan

Date: 2026-12-13. Status: manual-key development implementation authorized; live schema changes require separate approval.
Specification: [Australian delivery partner integration](spec.md).

Progress: the [quote-only pilot](development-pilot.md) was deployed previously.
The owner then accepted merchant-created accounts and key entry in Mark8ly.
The [manual connection implementation](manual-connection.md) adds the partner UI,
secure credential boundary and lifecycle adapter locally. It is disabled and has
not been deployed or tested against real provider credentials. Its migration must
not pull unrelated migrations into schema-163 development.

## Delivery approach

Build a thin vertical slice in the current marketplace API and admin/storefront
applications. Reuse shipping, warehouse, order, payment, outbox and tracking
owners. Keep current managed shipping and merchant-managed delivery working.
This plan adds a tenant-owned partner connection; it does not replace the
existing managed-shipping plan or assume its uncommitted work is complete.

Implement with red → green → refactor at each behavioral step. Use isolated
synthetic tenants/stores and deterministic clocks/HTTP fixtures. Real database
constraints require real Postgres tests; provider certification requires staging
evidence. Documentation validation does not require application builds.

## Phase 0 — Provider qualification and baseline

Owners: product/partnerships and adapter engineer.

1. Record the current branch, working-tree changes and existing shipping test
   baseline. Coordinate overlapping work before touching these files.
2. Use graft call tracing before changing existing shipping symbols; inspect
   current routes, generated contracts, tenant/RLS conventions and worker wiring.
3. Obtain Shippit's supported partnership/onboarding contract. Confirm whether
   OAuth, scoped key issuance or account provisioning is actually available.
   Obtain documented staging access and determine the purchase boundary.
   The official authentication guide confirms one account/key per store location;
   design and verify account allocation for separate tenants and second warehouses.
   Resolve the signup's mandatory platform field for live merchants: Mark8ly/custom
   is absent from its current choices. The non-selling developer staging account
   has been completed, but its API key is gated by provider payment details.
4. Qualify Starshipit and the existing ShipEngine option against the same gates
   if Shippit cannot meet automatic onboarding or direct merchant billing.
5. Document carrier access, AU serviceability, commercial pricing, subscription
   costs, support, data processing, idempotency, webhooks and billing limitations.
6. Publish the evidence matrix and final provider ADR. Do not email providers
   or create external accounts automatically under this documentation task.

Exit: agreed provider and connection method, supported capabilities, staging
contract, clear billing owner. Fully automatic onboarding remains blocked until
delegated authorization/provisioning is verified. Platform work in phases 1–2
may proceed against fixture contracts; production adapter promises may not.

Decision checkpoint: the product owner requested automated account/key connection.
Do not spend the full Shippit adapter implementation effort before qualifying
that requirement or explicitly agreeing to an assisted API-key pilot. No public
evidence obtained so far proves Shippit meets automatic onboarding. The next
external dependency is Shippit's supported custom-platform signup and delegated
merchant-account provisioning/authorization contract, not another store profile.

## Phase 1 — Canonical contracts and durable connection state

Owner: backend engineer.

Likely touchpoints: `internal/shipping/`, admin shipping handlers, canonical
schema owner, route/CLI manifests and a new forward-compatible migration.

1. Define connection ID versus provider ID versus underlying carrier/service ID.
   Keep merchant/platform ownership and test/live identities explicit.
   Bind each Shippit connection to one tenant/store/warehouse and provider account.
   Support multiple such connections for multi-origin stores; a provider-name-only
   config cannot represent that relationship. Verify how existing one-provider-per-
   store constraints must evolve before adding multi-location connections.
2. Define connection readiness, quote, booking operation, normalized event and
   delivery-charge schemas. Reuse existing types where semantics match; bridge
   units, money and old status vocabulary explicitly.
3. Design additive persistence for connection attempts, operations, credential
   references and provider account binding. Reuse current inbox/outbox/ledger
   records where adequate. Never store secret payloads in these records.
4. Add scoped constraints/RLS and migration compatibility for existing shipments;
   no live migration execution in this phase's code change.
5. Add proposed connection routes without conflicting with existing
   `/shipping-connections`, settings and order shipment routes. Update schema,
   generated client/CLI operations and route coverage together.

First failing tests: forbidden tenant/store access; illegal readiness transition;
same key/different payload; concurrent duplicate commands; existing consumers
reading additive fields and status compatibility mappings.
Include two tenants with different pickup origins and a single store with two
warehouses/accounts. Reject foreign or mismatched warehouse/account selections.

Exit: canonical contracts and real-Postgres state tests pass; existing endpoints
remain compatible. A fixture-backed connection can report accurate setup state.

## Phase 2 — Credential provisioning boundary

Owners: security and AWS/platform engineer.

Likely touchpoints: `internal/carriersecrets/`, private control-plane broker,
`infra/aws/` owning infrastructure and connection initialization.

1. Review the prohibition on application-role SSM writes and define a separate
   control-plane role/trust boundary. Keep marketplace/webhook/worker roles read-only.
2. Implement server-derived tenant/store/connection/mode paths, expiring grants,
   exact-parameter access, KMS permissions and bounded session-policy issuance.
   Never accept arbitrary role ARNs, parameter paths or provider hosts from clients.
3. Add secure in-memory exchange/submission to SSM, atomic credential bundles,
   generation/expiry metadata and no-read-back responses.
4. Persist setup intent before external effects and reconcile SSM/DB partial
   failures. Serialize refresh and preserve credential/account binding on reconnect.
5. Remove logging/body capture from sensitive ingress paths and test the real
   logging/serialization surfaces with canary values; canaries are not credentials.
6. Ensure AWS tenant connection paths fail closed when SSM is unavailable and
   cannot use legacy inline/OpenBao fallback. Keep legacy migration separate.

First failing tests: cross-tenant/path confusion; unauthorized write/read;
SSM/KMS denial; successful SSM write followed by DB failure; expired grant;
refresh-generation race; canary leaking through errors/logging/events.

Exit: security review and exact-resource policy tests pass; no application writer
permissions, no plaintext persistent credentials and no routine manual tenant setup.
Any live IAM/credential action follows verified development-target authorization.

## Phase 3 — Shippit adapter or selected qualified alternative

Owner: adapter engineer, using the provider decision from phase 0.

Likely touchpoints: new concrete adapter under `internal/shipping/`, resolver,
capability metadata and adapter fixture/conformance tests.

1. Capture documented request/response/error fixtures with no customer data or
   credentials. Record API version, host/environment and observed limitations.
2. Implement account verification, quotes, provider-order creation, label fetch,
   explicit booking and tracking through private native DTOs and canonical mapping.
3. Add only verified optional pickup, cancellation, returns, subscription and
   charge-reconciliation operations. Advertise unsupported features accurately.
4. Preserve Shippit's separate order/label/book states and confirmed charge boundary;
   inspect payload success/failure semantics rather than trusting HTTP 200 alone.
5. Define lookup/reference/idempotency behavior for ambiguous bookings and
   reject unsafe retries. Enforce outbound deadline, size and redirect/host limits.
6. Build a second fixture-backed adapter with distinct native field/status shapes
   to prove the canonical seam without constructing a plugin framework.

First failing tests: unit/currency conversion; missing fields; malformed success
envelopes; 401/403/429 and Retry-After; 5xx; timeout after remote success;
multi-parcel tracking; cancellation/refund refusal; unsupported capability.

Exit: canonical conformance suite passes for both fixtures; the real adapter
matches the verified provider workflow. This is contract evidence, not staging acceptance.

## Phase 4 — Owner connection journey

Owners: backend and admin UI engineers.

Likely touchpoints: shipping settings client/API, connection/callback handlers,
warehouse selection and existing UI design-system components.

1. Add a country-eligible provider catalogue and a clear Connect action with
   connection method, direct billing and prerequisites.
2. Implement the verified provider-hosted authorization/provisioning flow with
   session/tenant-bound single-use state and PKCE where supported.
3. If a manual API-key pilot is selected, label it explicitly, send the key once
   to the protected boundary and never show, store in browser, or prefill it.
   Do not count this pilot as completed automatic onboarding.
4. Confirm existing warehouse/contact details, preview authorized remote settings
   synchronization and safely configure subscription coexistence.
5. Render ready, action-required, degraded, reconnect, expired, failure and unknown
   billing states; preserve safe progress across reloads and tenant switches.
6. Explain disconnect consequences and support consented active-shipment tracking
   where credentials remain authorized. Preserve platform-owned connection rules.

First failing tests: callback replay/login or tenant switch; owner permission
revoked mid-flow; missing billing/warehouse; unavailable provider; double click;
secret field clearance; keyboard/focus and status announcements.

Exit: synthetic owner completes the configured journey and sees persisted readiness;
fulfilment staff can use connections but cannot access credentials or connect accounts.

## Phase 5 — Checkout, fulfilment, events and delivery charges

Owner: shipping/order engineer.

1. Bind/revalidate quote/account/service/origin/parcel input and expiry through
   existing storefront shipping routes and checkout allocation.
2. Extend existing shipment commands to persist intent and account identity,
   perform explicit booking approval, and expose durable operation outcomes.
3. Verify webhook ingress and persist a durable inbox before acknowledgment.
   Unverified callbacks can trigger only bounded authoritative polling.
4. Normalize provider updates, handle late events/corrections and partial delivery,
   and commit shipment effects/outbox events atomically. Deduplicate notifications.
5. Reuse tracking workers with rate limits, tenant fairness, stale metadata,
   dead-letter handling and authorized replay.
6. Separate delivery charges from customer payments and checkout fees. Implement
   supported provider charge/refund reads; otherwise show provider-managed billing.

First failing tests: expired/tampered quote; split/partial fulfilment; concurrent
booking; worker crash after purchase; forged/duplicate/out-of-order events; duplicate
poll plus webhook; unsupported charge API; cancellation without confirmed refund.

Exit: one canonical order journey works without native provider data in the UI;
managed shipping, own delivery, existing payment and legacy shipment flows regress cleanly.

## Phase 6 — Certification, development pilot and production readiness

Owners: platform engineering, product owner and provider partner.

1. Run affected local tests/checks for the exact change. Review owning AWS
   instructions before infrastructure edits. Verify AWS identity/account/region
   and exact development functions/resources before authorized dev mutation.
2. Deploy represented infrastructure/app artifacts only to the verified development
   target; provision sandbox credentials through the secure control-plane path.
   Obtain named approval for migrations, rotations or other governed live actions.
3. Exercise two synthetic tenants end to end: connect, verify, quote, approve
   staging booking, label, track, partial delivery, cancel/refund result and disconnect.
   Provider staging is not permission to generate real postage charges.
4. Capture real provider limitations and verify monitoring, stale-state rendering,
   backlog recovery, throttling and unknown-purchase escalation.
5. Measure the specification's targets under agreed load/quotas; record measured
   values and costs rather than declaring an untested SLA.
6. Prepare support runbooks, data-retention decisions, controlled enablement,
   expand/contract compatibility and purchase-aware recovery. Disable new booking
   exposure while preserving existing tracking if a provider is unhealthy.
7. Present production evidence and exact rollout scope for named approval.

Exit: all claimed capabilities have staging evidence, automatic onboarding has
its own acceptance proof, risks/limitations are documented, and production remains
disabled until its specific approval. No provider key rotation or account migration
is bundled with release.

## Validation commands and evidence

These are planned commands, not commands executed for this documentation change.
Select actual repository scripts/package names when implementation begins.

- Backend, from `services/marketplace-api`: focused `go test` for shipping,
  carriersecrets and changed handlers; real-Postgres integration suites;
  `go test -race` for affected concurrent packages; `go vet` and `go build`
  for affected targets; `gofmt` and configured Go lint gates.
- Frontend: affected workspace's component/unit scripts, typecheck, lint and
  Next.js build where routing/actions/caching change; existing operator journeys
  for shipping settings, labels and delivery timeline.
- Contracts/infra: generated schema/route/CLI drift checks, SST configuration
  validation, IAM exact-resource and tenant-isolation tests, sensitive-log scan.
- Acceptance: provider staging API results plus actual UI/persisted-state evidence,
  keyboard/focus checks, duplicate purchase/notification assertions and recovery results.

Each implementation checkpoint records changed contracts/files, failing then
passing tests, commands/results, environment/artifact identity and unverified
acceptance. Do not report a fixture or simulator as provider-certified behavior.

## Completion checklist

- [ ] Final provider and delegated onboarding capability are supported by evidence.
- [ ] Merchant account and direct billing ownership are agreed.
- [ ] Canonical contracts and optional capability enforcement are versioned.
- [ ] Control-plane credential writes and scoped application reads pass isolation review.
- [ ] Quote, booking, tracking and financial unknown outcomes are truthful and recoverable.
- [ ] Existing managed shipping and own-delivery behavior are preserved.
- [ ] Two fixture adapters pass conformance; the real provider passes staging acceptance.
- [ ] Routine onboarding needs no platform operator to handle merchant secrets.
- [ ] Runbooks, costs, monitoring, retention and production approval are complete.
