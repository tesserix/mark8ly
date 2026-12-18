# Australian delivery partner integration specification

Status: design with a locally implemented manual-key staging slice; provider acceptance and rollout remain gated.
Date: 2026-12-13.
Companion: [Implementation plan](plan.md).

Current implementation evidence: [deployed quote-only pilot](development-pilot.md)
and [manual connection implementation](manual-connection.md). The owner accepted
merchant-created accounts and manual API-key entry as the initial onboarding
method. The new UI, private credential provisioner and lifecycle adapter are built
and tested locally but remain disabled and undeployed. Fully automated provider
account/key issuance remains unverified.

## 1. Outcome and scope

An Australian merchant opens **Settings → Shipping → Delivery partners**, chooses
a supported partner, selects **Connect**, completes any provider consent/billing
steps, confirms their pickup location, and sees a truthful readiness result.
Mark8ly then handles contract translation, credential resolution, quotes,
fulfilment commands, tracking synchronization and supported delivery-charge
reconciliation. Routine merchant connections require no Mark8ly operator to copy
keys, create tenant resources by hand, or repair configuration.

Here, “delivery agent” means the Mark8ly delivery integration capability and its
provider adapters. A driver recruitment platform, driver mobile application,
route optimizer and Mark8ly-employed courier fleet are outside this scope.

The merchant owns the provider account and delivery liability. The provider owns
carrier access, account approval, billing and physical delivery. Mark8ly owns
the integration, tenant isolation, reliable commands, customer-facing status and
support for integration failures. Automation reduces routine administration;
it does not eliminate platform maintenance or exception support.

Initial scope: Australian-origin domestic parcel delivery, AUD, one real
aggregator adapter, merchant-owned accounts, explicit booking approval and
automatic tracking. Additional countries/providers use the same versioned
contracts. Same-day services, international customs, COD, claims automation,
automatic purchasing and provider-account provisioning are enabled only after
their separate capability gates pass.

## 2. Provider decision and evidence

### Recommendation

Prioritize **Shippit** for Australian partner discovery and the first new
tenant-owned adapter. It is a shipping aggregator rather than a single physical
carrier. Its documented workflow covers quote → order → label → book → track,
merchant settings, operating hours and returns. This makes it a strong fit for
one integration serving several carrier choices and pickup workflows.

This is a provisional fit recommendation, not a measured market-wide winner,
a price guarantee, or a statement that a commercial agreement exists. The best
provider for the original fully automated requirement must also support delegated
merchant onboarding and direct merchant billing. The agreed manual-key journey
can proceed independently; do not implement invented
OAuth or API-key-creation endpoints.

| Candidate | Fit and role | Verified evidence / remaining qualification |
| --- | --- | --- |
| Shippit | Preferred AU aggregator candidate for the new tenant-owned connection | Public developer guide read: quotes, orders, labels, booking, tracking, merchant settings, staging and returns. Public onboarding requires activation, billing details, enabled carriers and copying an API key. Delegated onboarding, key issuance, webhook authenticity and direct-billing terms need partner confirmation. |
| Starshipit | Alternative aggregator to qualify against the same gates | Developer centre read; it redirects readers to its current API reference. Current reference returned a JavaScript shell, so authentication, provisioning, billing and operation details were not verified in this review. |
| ShipStation API / existing ShipEngine adapter | Preserve current integration and evaluate reuse before adding overlapping coverage | Existing repository contracts and simulations are documented in [provider contracts](../provider-contracts.md). AU routing does not prove AU carrier sandbox support or delegated merchant onboarding. Qualify commercial account ownership separately. |
| Direct Australia Post / StarTrack | Future option where merchants require a direct carrier relationship | Direct AU-specific commercial, API and onboarding qualification remains open. The attempted shipping API information URL returned a 404 page; no API capability is inferred from that page. |
| Sendle | Additional parcel-provider candidate for later qualification | Developer-site requests failed DNS resolution even outside the sandbox. Current service availability, commercial terms, authentication and APIs are unverified; exclude from the launch catalogue until checked. |

### Source register

Reviewed on 2026-12-13. These are documentation observations, not sandbox tests.

- [Shippit developer centre](https://developer.shippit.com/): account activation,
  payment details, API-key copying, API scope and staging URL.
- [Using Shippit APIs](https://developer.shippit.com/dev_guide/using_apis/using_apis.html):
  carrier enablement and workflow.
- [Authentication](https://developer.shippit.com/dev_guide/using_apis/authentication.html):
  one API key per account, one store location per account; multiple origins
  require multiple accounts/keys. Location allocation must be arranged with
  Shippit. Bearer credentials identify the merchant; platform/partner headers
  identify the integration and do not confer merchant-provisioning authority.
- [Merchant settings](https://developer.shippit.com/api_guide/merchant.html):
  `GET /merchant`, `PATCH /merchant`, operating hours and webhook URL fields.
  These are existing-account operations, not merchant creation APIs.
- [Tracking and updates](https://developer.shippit.com/dev_guide/tracking/tracking_updates.html):
  lifecycle mapping, booking/charge boundary, multi-parcel statuses and cancellation restrictions.
- [Starshipit developer centre](https://developers.starshipit.com/), read;
  [current API reference](https://api-docs.starshipit.com/), shell retrieved only.
- [Existing Mark8ly provider evidence](../provider-contracts.md) and
  [managed shipping design](../managed-shipping-plan.md).
- [Marketplacer's documented seller connection flow](https://support.marketplacer.com/hc/en-us/articles/11406525053197-Third-party-shipping-Set-up-Shippit-integration),
  read in the browser: each seller links their Shippit account by submitting its
  API key in the seller portal. This is corroborating evidence of a real
  multi-seller integration pattern, not a Shippit partnership/provisioning contract.

### What a new Mark8ly merchant actually does

Distinguish connecting an existing shipping account from creating that account.
The publicly documented Shippit model supports the former using merchant API
credentials; it does not establish a Mark8ly-controlled account/key creation API.
The customer-facing journey must therefore disclose the actual connection method.

**Publicly documented account model, proposed Mark8ly connection UI:**

1. A new merchant creates their Mark8ly tenant/store and saves their own warehouse
   address, contact details and pickup hours in Mark8ly.
2. In Delivery partners, they choose Shippit. If they have no account, Mark8ly
   directs them to Shippit-hosted setup. They complete their own account, origin,
   provider terms and provider-required billing/carrier activation. Mark8ly does
   not collect their provider password or payment-card details.
3. They obtain that location's API key from Shippit Settings → Integrations → API keys and
   submit it once through Mark8ly's protected connection API. This step is manual
   unless an approved delegated connection flow is subsequently verified.
4. Mark8ly validates access and verifies the account's pickup location against the
   merchant's selected warehouse. A mismatch requires correction; the integration
   must not overwrite an unrelated account's address to force a match.
5. The credential provisioning boundary stores the key in tenant/store/connection
   scoped SSM SecureString. Mark8ly registers its own event subscription where
   supported, checks readiness and reports Connected or a specific next action.
6. The merchant uses Mark8ly for quotes, approved booking, labels, tracking and
   supported charge reconciliation. Our backend resolves only their connection
   credentials and translates provider contracts. Storefront clients never call
   Shippit directly or receive its key.

Steps 3–6 describe the complete target journey. At the initial review, Mark8ly
supported ShipEngine, Delhivery and Ninja Van and had no Shippit integration.
The subsequent development pilot implements only a staging quote/origin probe;
customer account connection and the full shipment lifecycle remain unfinished.

**Desired automatic journey:** merchant chooses Connect Shippit → completes
provider-hosted consent/account/billing if required → returns to Mark8ly → the
backend obtains scoped credentials and completes steps 4–6. This requires a
documented delegated authorization/provisioning agreement. Treat this as a hard
provider-selection criterion if manual key copying is unacceptable; Shippit is
not yet qualified for that criterion. Do not substitute UI scripting, merchant
password collection, or undocumented web-app endpoints for the missing contract.

**Isolation example:** Tenant A / Store A / Melbourne warehouse maps to its
Shippit account/key; Tenant B / Store B / Sydney warehouse maps to a different
account/key. Both use the same Mark8ly API and adapter implementation. The one
development account being created is one synthetic merchant, not a parent account
that proves all customers can be provisioned beneath it. Separate credentials
alone do not prove direct-billing ownership; confirm those commercial terms.

For a second warehouse, connect its own provider account/key under the same
Mark8ly tenant/store. Persist the association as tenant → store → warehouse →
connection → provider account. One Shippit connection has one bound origin; it
cannot quote/book for another warehouse by changing a request address. Historical
shipments retain their original account/origin binding. An address change requires
revalidation and consented provider synchronization; a new location requires a
new supported account allocation. A shared-company model remains unqualified.

**Staging UI observation:** the business-profile screen currently requires a
selling-platform selection and offers neither Mark8ly nor a custom/Other choice.
Submitting the test profile without a platform returned “Select at least one
platform.” This is a constraint in the observed signup path, not proof that custom
API integrations are unsupported: Shippit's authentication guide explicitly
documents identifying custom software in `x-shippit-platform`. Obtain Shippit's
supported signup path or platform registration for live Mark8ly merchants.
The integration-only staging account was subsequently completed with “I don't
sell online,” because that developer account itself conducts no sales. Do not
apply that classification to live online-selling merchants. The staging API-key
page now requires payment details before key generation; none were entered.

### Provider acceptance gates

Record evidence and an owner for each gate before enabling a real connection:

1. AU pickup/postcode coverage, rural/remote areas, PO Boxes/Parcel Lockers,
   parcel limits, prohibited goods, service levels and actual carrier access.
2. Platform partnership terms permitting many independently owned merchant
   accounts, data processing, support escalation and direct merchant billing.
3. Supported delegated authorization or merchant/subaccount provisioning,
   token/key issuance, scopes, expiry, renewal, revocation and sandbox access.
4. Quote validity and tax/surcharge treatment; exact command that purchases
   postage; account credit requirements; refund/void and invoice semantics.
5. Safe reference lookup or native idempotency after ambiguous booking outcomes.
6. Webhook authentication, subscription registration, retries, delivery IDs,
   ordering and polling/reconciliation endpoints, including rate limits.
7. Auditable end-to-end sandbox results, costs and operational ownership.

Compare qualified finalists on onboarding steps, postcode/service coverage,
total subscription plus per-shipment costs, merchant billing, reliability,
support and adapter effort. Use representative merchant parcel/postcode baskets;
do not assume national coverage or lowest prices from marketing claims.

## 3. Existing repository boundaries

Extend `services/marketplace-api/internal/shipping`; do not create a new standalone
delivery service. The existing `Carrier` contract already owns rates, shipment
creation, tracking and cancellation; optional interfaces cover label fetch,
warehouse synchronization, pickup and returns. `internal/delivery` instead owns
merchant-managed flat-rate options and couriers; preserve that distinction.

Reuse these integration points, checking their current working-tree contracts
before implementation:

- `internal/shipping/carrier.go`, `resolver.go`, `managed.go`, `selection.go`.
- `internal/carriersecrets/` and its existing exact-name SSM reader.
- `internal/handlers/admin/settings.go`, `shipping_connections.go`, `shipments.go`.
- `internal/handlers/storefront/shipping_rates.go`, `shipping_options.go` and checkout.
- `internal/handlers/public/` and the existing tracking worker.
- `apps/admin/components/settings/ShippingSettingsClient.tsx`, order shipping UI,
  and `apps/storefront/lib/shipping-display.ts`.
- `infra/aws/sst.config.ts`, shipping connection configuration, CLI operation and
  route manifests, and existing migration/schema conventions.

Current managed shipping is a separate platform-owned product. Reserved
`mark8ly_` identities and existing own-delivery options must coexist with new
merchant-owned connections. Do not replace the current managed ShipEngine path
with Shippit or imply that development simulations are live Australian carriers.
Existing uncommitted shipping work is a dependency to coordinate, not overwrite.

## 4. Onboarding experience and state

The catalogue reports `provider_id`, display name, origin countries, supported
services, connection method, billing owner, verified capabilities and availability.
Only certified providers appear as connectable. Show **Coming soon** or **Partner
setup required** when authorization/provisioning is not available.

Supported connection methods are explicit:

- `oauth`: provider-hosted consent and server-side token exchange, only where verified.
- `partner_provisioning`: provider-supported creation/linking and scoped credential
  issuance under an approved partnership; no scraping or merchant-password collection.
- `api_key`: merchant obtains a key in the provider portal and submits it once
  through a protected field. This is an assisted fallback, not automatic issuance.

Fully automated onboarding requires the first or second method. The public
Shippit documentation currently establishes only API-key setup. An API-key pilot
must be explicitly labelled as such and cannot satisfy the automatic-onboarding
launch criterion. An arbitrary key generated by Mark8ly cannot authenticate to
a provider; provider tokens and API keys must come from that provider.

Happy path:

1. Choose partner; display provider terms, direct billing and any account prerequisites.
2. Recheck owner authority, start a short-lived connection attempt and continue
   to provider-hosted authorization/account setup, or the clearly labelled key flow.
3. Validate the provider account identity and scopes; persist credentials securely.
4. Reuse the store warehouse and prefill safe business details. Preview any remote
   merchant-setting change; apply it only with consent and verified location mapping.
5. Register this connection's subscription where supported. Never overwrite a
   merchant's existing webhook configuration without an explicit supported strategy.
6. Validate account billing readiness and carrier availability if exposed; otherwise
   show `unknown` with a provider-portal action. Run a non-purchasing serviceability check.
7. Show **Connected**, **Finish setup**, or **Reconnect**, with a specific next action.

Connection state machine:

`not_connected → authorizing → configuring → ready`

Branches: `authorizing → failed/expired`; `configuring → action_required/failed`;
`ready → degraded/reconnect_required/disconnecting`; `disconnecting → disconnected`.
Reconnect creates a new credential generation on the same connection; account
replacement requires explicit confirmation and cannot reassign old shipments.
Store `reason_code`, `next_action`, `last_verified_at` and `version` alongside state.
Keep billing readiness (`ready/action_required/unknown`) and event freshness
separate; one boolean must not imply every integration capability is healthy.

Authorization attempts expire after 10 minutes by default. Refreshing/resuming
the page reads the persisted attempt; canceling a browser wait does not cancel
accepted remote work. Account switching invalidates the current authorization
attempt. Show no secret, old-tenant data or raw internal IDs in normal UI.

## 5. Ownership, contracts and adapter design

```mermaid
flowchart LR
    M[Merchant owner] --> UI[Mark8ly admin]
    UI --> API[Authenticated shipping API]
    API --> DB[(Existing database: scoped state and outbox)]
    API --> B[Private credential provisioning boundary]
    B --> P[Provider authorization and account APIs]
    B --> S[(SSM SecureString + KMS)]
    API --> A[Canonical shipping contracts and adapter]
    A --> R[Read-only scoped credential resolver]
    R --> S
    A --> P
    P --> W[Public verified webhook ingress]
    W --> I[(Durable inbox)]
    I --> N[Normalizer and reconciliation worker]
    N --> DB
    DB --> C[Order timeline and authorized storefront views]
```

The database owns connection state, shipment intent and normalized history. The
provider owns physical tracking and provider-side charges. Existing order and
payment modules retain their authoritative state; the shipping module publishes
validated events through the existing outbox/worker pattern rather than writing
another domain's tables directly.

Use one canonical schema source following repository conventions, generating
Go/TypeScript/CLI contracts where supported. Public contracts never expose native
provider payloads, credentials or arbitrary adapter configuration. Provider DTOs
and translation tables stay private to the adapter. No runtime plugin framework
or arbitrary merchant-provided provider URL is required.

### Canonical objects

| Object | Required semantics |
| --- | --- |
| Connection | Opaque ID; tenant/store and bound warehouse; provider; merchant/platform ownership; provider account identity; test/live environment; connection method; state/version; capabilities; secret reference/generation; verification timestamps. Secret references remain internal. Shippit requires one account/key per location. |
| Quote | Opaque ID; connection, underlying carrier and service IDs; origin warehouse; parcel allocation; input hash; amount/currency/GST/surcharges; expiry; estimate with timezone and confidence/source. Unknown estimates/tax are explicit null/unknown. |
| Delivery request | Order and fulfilment allocation, immutable address/parcel snapshot, quote ID, expected version and authorized purchase intent. Validate remaining quantities, origin and service again server-side. |
| Shipment | Connection and provider account snapshot; provider order/shipment IDs; carrier/service; parcel IDs, quantities, tracking identifiers, label reference; delivery and booking states; timestamps/version. Tracking number alone is not globally unique. |
| Event | Canonical event ID/version; tenant/store/connection; shipment/parcel; provider event ID/status; normalized type; occurred/received times; source and correlation IDs. No full customer address or raw payload in general events. |
| Delivery charge | Shipment/booking command; estimated/confirmed amount and currency; tax certainty; provider charge/refund references; billing owner; financial status and source timestamps. Missing evidence is `unknown`, not zero or paid. |

Use ISO country/currency codes, integer grams and integer millimetres on new wire
contracts; translate explicitly to existing centimetre/decimal contracts. Money
uses integer minor units at the wire boundary with currency-specific validation;
existing decimal money remains valid internally. Reject negative dimensions,
unsupported precision, currency mismatch and ambiguous units. Preserve AU
postcode leading zeroes as strings, use IANA pickup timezones and UTC instants,
and validate required contact/address fields without assuming every AU service
accepts PO Boxes, Parcel Lockers or authority-to-leave.

### Capability-oriented contracts

Keep the existing `Carrier` interface stable where feasible. Add small optional
consumer-owned interfaces for account verification, connection authorization,
explicit booking, webhook normalization/subscription and billing reconciliation
only as the first adapter needs them. A provider that separates create, label
and purchase must expose that distinction; `CreateShipment` must not silently
promise a booked pickup if only a provider order exists.

Capabilities include `quote`, `create`, `label`, `book`, `track`, `cancel`,
`pickup`, `return`, `webhook`, `account_link`, `account_provision`,
`credential_refresh`, `billing_read`, `refund_status`, `proof_of_delivery`.
They are verified per provider/account/environment, with unsupported operations
returning `capability_unsupported`, never an invented success or empty result.
Catalogue metadata and backend enforcement use the same capability registry.

Adding a provider requires adapter DTOs/mappers, declared capabilities,
authorization configuration, error/status maps, conformance fixtures, sandbox
evidence and catalogue metadata. Checkout and order pages continue using canonical
contracts without provider-specific branches. Validate this seam with two distinct
fixture-backed adapters; fixtures do not constitute a second production integration.

## 6. Proposed API surface

These are proposed additions under the existing authenticated store route, not
claims that routes already exist. Reuse existing endpoints where their contracts
already fit; do not register conflicting paths or rename current consumers.

| Method and relative path | Responsibility |
| --- | --- |
| `GET /delivery-providers` | Eligible catalogue, connection methods and verified capabilities; existing settings read authority. |
| `GET /shipping-connections` | Extend existing safe listing compatibly; fulfilment users see usable connections without secrets. |
| `POST /shipping-connections` | Owner starts connection with provider/mode and idempotency key; returns attempt ID, state and safe next action. |
| `GET /shipping-connections/:id` | Authorized readiness, safe account display name, capability and freshness metadata. |
| `POST /shipping-connections/:id/credentials` | Owner-only one-time key submission to the private credential boundary; no echo/read-back. |
| `POST /shipping-connections/:id/verify` | Non-purchasing verification and asynchronous setup reconciliation. |
| `POST /shipping-connections/:id/disconnect` | Stop new bookings; expose consequences for outstanding shipments and optional revocation. |
| `GET /shipping-operations/:id` | Durable command outcome, including pending/unknown and next safe action. |
| Existing shipping-rate and order shipment routes | Add opaque connection/quote/operation identities compatibly; keep established order routes. |

Provider callback is a separate fixed public route, scoped by a server-stored
authorization attempt. Webhooks extend the existing `/carrier-webhooks/:provider`
family with opaque subscription identity where supported. Callback state is
single-use, CSPRNG-generated and bound to tenant, store, owner session, provider,
environment and redirect allowlist. Use PKCE and the provider's documented OAuth
flow where available; validate account binding and recheck current membership.

All mutating business commands have tenant/store-scoped `Idempotency-Key` and
request-hash validation; same key/different payload returns a conflict. Use the
repository response/error envelope and permissions. Stable codes include
`provider_unavailable`, `action_required`, `reconnect_required`,
`service_unavailable`, `quote_expired`, `booking_outcome_unknown`,
`capability_unsupported`, `version_conflict`, `rate_limited` and
`credential_store_unavailable`. Pending commands return 202 plus operation ID;
foreign resources return 404. Do not pass native provider errors to clients.

## 7. Tenant credentials and AWS security

“AWS SM” is implemented here as **SSM Parameter Store SecureString**, consistent
with the branch's `AGENTS.md`; this specification does not authorize adopting
AWS Secrets Manager or another application-credential store.

Parameter convention:

`/mark8ly/<stage>/tenants/<tenant-id>/shipping/<store-id>/<connection-id>/<mode>/credentials`

Use an atomically versioned credential bundle small enough for the chosen SSM
tier. Keep tokens, API secrets and webhook verification keys only in encrypted
parameters; persist only opaque references, generation, expiry and safe metadata
in the database. App-wide partner credentials use separately scoped application
paths. Existing accounts and stage boundaries remain isolated by AWS account.

Normal application roles have no `ssm:PutParameter` or `ssm:DeleteParameter`.
Introduce a dedicated private **control-plane provisioning role/broker**, with
an independently reviewed trust policy, to exchange credentials and perform
exact-path writes. Do not grant writer permissions to the marketplace Lambda,
webhook handler, tracking worker or generic application role. Infrastructure
must establish this separate provisioning boundary before enabling tenant writes.
Broker authorization derives the path from verified connection state and an
expiring single-purpose grant; callers cannot submit an arbitrary path, role,
tenant ID or provider URL. It returns metadata and references only.

Read access is scoped to required exact parameters, using a trusted broker/session
policy where a shared runtime serves multiple tenants. The session issuer derives
the permitted reference from the authorized tenant/store/connection and applies
an exact-resource allowlist; it cannot accept a caller-chosen policy. An STS
session policy narrows a role's existing permissions and cannot grant new ones.
Document both the base permission boundary and session-policy tests. No wildcard
read over `/mark8ly/*`, recursive parameter enumeration or unrelated credentials.
KMS grants must match parameter access and the supported SSM encryption context.

Credential values travel only over authenticated TLS and in process memory for
the immediate exchange/write/read. Never place them in logs, traces, analytics,
request capture, CLI arguments, files, Lambda environment values, queues or
general event payloads. Disable body logging on secret submission and callbacks;
redact authorization codes and tokens at ingress. Manual key input has no browser
storage, autocomplete, read-back or prefilled value. OAuth verifiers/state that
must survive restarts use protected short-lived control-plane storage; sensitive
material belongs in SSM, not plaintext database columns.

Persist `configuring` before remote work; write SSM before marking `ready`.
SSM success followed by database failure is reconciled by operation identity and
generation metadata, without requesting a new provider credential blindly.
If a credential exchange succeeds but its only token is lost before SSM commit,
leave the connection failed/action-required and use the documented reconnect or
provider recovery flow. Never claim ready or fall back to inline/in-memory
production credential storage.

Refresh is serialized per connection with optimistic generation checks; revoked
credentials disable new purchases. Tenant-owned active shipment tracking uses
only still-authorized credentials. Disconnect disables new commands immediately;
offer a consented tracking-drain mode or immediate revocation with a clear loss
of further updates. Deletion, production revocation/rotation and credential
migrations require the applicable named approval; this document grants none.
Moving existing OpenBao credentials to SSM is a separate storage-only migration:
copy unchanged, verify all readers, then retire the original with approval.

Threats covered: another tenant attempting account/label access, forged/replayed
webhooks, stolen provider credentials, malicious callback URLs, purchase replay,
and compromised shared runtime authority. Reauthorize every object and worker
operation; authenticated network location alone is insufficient.

## 8. Booking, tracking and payment semantics

### Booking and purchase

Checkout quotes are bound to store, connection, origin, parcel allocation,
address hash, carrier/service, currency, version and expiry. Reprice/revalidate
at checkout and before purchase; a changed price above the merchant's authorized
amount requires new approval. Never silently select another account/service.

Shipment intent is durable before the remote call. Persist a stable provider
reference and operation identity; perform network I/O outside DB transactions.
Model `requested → submitting → confirmed` with `failed` and `outcome_unknown`
branches. For Shippit, order creation, label preparation and booking are distinct
steps; documented `ready_for_pickup` means booking has occurred and the merchant
has been charged. Label readiness alone does not prove carrier booking.

Label purchase/booking remains an explicit authorized merchant action, preserving
current behavior. Connecting an account or receiving an order does not authorize
postage spending. A future opt-in auto-book policy must state order payment
prerequisites, service choice, price cap, exclusions and a pause control.

On timeout after possible purchase, reconcile by provider reference/native
idempotency before retry. If the provider cannot safely establish the outcome,
hold `outcome_unknown`, prevent a second purchase and show a support action.
Cancellation success and postage refund approval are separate outcomes.

### Tracking

Persist verified webhook receipt durably before acknowledging it. Scope receipt
deduplication by provider account/connection and provider event ID; use a documented
deterministic digest when no event ID exists. Validate signature, timestamp and
replay window if provided. If authenticity cannot be cryptographically verified,
treat the webhook only as a bounded hint to fetch authoritative status; it cannot
directly mark delivery or change financial state. Never trust tenant/order IDs
from webhook JSON or resolve globally by tracking number alone.

Normalize into a versioned status vocabulary compatible with existing consumers:
`pending`, `label_created`, `booked`, `picked_up`, `in_transit`,
`out_for_delivery`, `delivery_attempted`, `awaiting_collection`,
`partially_delivered`, `delivered`, `exception`, `cancelled`, `returning`,
`returned`, `unknown`. Roll out additions through a compatibility mapping before
exposing new enum values to old clients. Keep raw provider status as restricted
metadata, without retaining the whole raw payload by default.

Shippit mapping examples: `order_placed → pending`, `despatch_in_progress →
label_created`, `ready_for_pickup → booked`, `with_driver → out_for_delivery`,
`completed → delivered`, `partially_completed → partially_delivered`,
`returned_to_sender → returned`. Confirm `parcel_completed` aggregation against
actual multi-parcel payloads; only mark an order delivered when every required
non-cancelled fulfilment allocation is delivered. Provider status corrections
require authoritative evidence and an auditable transition, not a simple numeric
status rank. Unknown statuses produce `unknown` plus an alert/reconciliation task.

Keep occurred and received times. Store late events in history without regressing
the current snapshot; use provider sequence/version when available and fetch a
snapshot when order is ambiguous. Notifications use durable deduplication so
webhook replay, polling and worker retries cannot send duplicate delivery emails.

Use the existing tracking worker for bounded polling fallback, with per-provider
quotas, jitter and tenant fairness. Target a 2-minute active-shipment poll interval
only where provider limits allow; show `last_updated_at`, source and stale state.
Retain disconnected connection identity on historical shipments. Returns are
their own fulfilments; they do not overwrite forward-delivery evidence.

### Payments and charges

Separate three money flows:

1. The customer's order payment remains owned by the existing payment integration.
2. The checkout delivery fee is a store pricing decision and an order price snapshot.
3. Provider postage, subscription, adjustments and refunds belong to the merchant's
   provider account, even when Mark8ly initiates an authorized booking.

Default to direct merchant-to-provider billing. Do not collect merchant card
details, become merchant of record, hold pooled wallets, or advance postage credit.
Use provider-hosted billing setup where available. Read balances/charges/refunds
only if the provider exposes a supported API; otherwise display **Managed by
provider** and a safe portal link. There is no assumed universal payments endpoint.

Confirmed provider charge/refund events update the delivery-charge ledger only.
They cannot mark the customer order paid or automatically refund its shipping
fee. Missing billing API/webhook evidence remains `unknown`; booking accepted
does not prove the final invoice amount or a refund settlement.

## 9. Persistence, failure handling and operations

Extend existing shipment/config models where compatible; add connection-attempt,
operation, inbox/outbox and charge records only where equivalent owners do not
already exist. All records include tenant/store scope and existing RLS context.
Use scoped foreign keys and uniqueness for active connection identity, command
idempotency and provider event identity. A store belongs to a tenant; do not
collapse those identifiers even if the initial UX is one store per tenant.

Commit normalized shipment changes, order-update intent and outbox event in one
local transaction. Bound outbound deadlines, retry budgets, concurrency, body
size and backlog. Honor `Retry-After`; retry network/429/eligible 5xx only when
the effect is safe. Permanent validation/authentication errors require correction
or reconnect. Dead-letter exhausted work with scoped replay and an operational
owner. No raw address/credential-bearing payload in dead-letter diagnostics.

Proposed acceptance targets, to validate under agreed dev load and provider quotas:

- Catalogue/connection reads: p95 ≤ 500 ms over a 30-minute test, excluding browser rendering.
- Quote request: completes within a 5-second end-to-end budget or returns explicit
  unavailable/partial results; the requested selected service never silently changes.
- Verified webhook acknowledgment: p95 ≤ 2 seconds after durable receipt over the test window.
- 99% of accepted valid events update Mark8ly projections within 60 seconds of receipt;
  provider event emission delay is reported separately.
- Active tracking older than 10 minutes is visibly stale; alert when the oldest
  unreconciled accepted event exceeds 5 minutes for 10 consecutive minutes.
- Zero cross-tenant reads/writes, secret disclosures or duplicate purchases in
  the adversarial acceptance suite; these are invariants, not percentile targets.

Measure operation latency/failure rate, connection completion/action-required
counts, provider throttling, oldest backlog, tracking staleness, unknown purchase
outcomes and reconciliation mismatches. Keep metric labels bounded; use scoped
IDs only in access-controlled diagnostics. Platform engineering owns integration
alerts; the merchant/provider owns account funding and physical-delivery disputes.

Proposed data policy pending product/legal confirmation: authorization attempts
expire at 10 minutes; retain minimal expired-attempt metadata for 7 days; retain
normalized event and deduplication evidence for at least 90 days or the verified
provider replay window, whichever is longer. Store no full raw payload by default.
Any temporary encrypted payload quarantine needs approved access and a maximum
7-day expiry. Labels/proof-of-delivery documents use private storage or authorized
proxy access; links are short-lived. Financial/order record and backup retention
follow existing approved policy, with processor deletion and backup expiry covered.

## 10. Acceptance scenarios and release gates

1. A new AU merchant uses verified delegated authorization, returns to the same
   store, and reaches ready without exchanging secrets with a Mark8ly operator.
   Provider-mandated consent/billing remains visible. API-key fallback is reported
   separately and cannot pass this automation criterion.
2. Missing billing, account approval, warehouse/contact data or carrier access
   produces actionable setup state, never false readiness or a zero quote.
3. Two tenants using the same provider cannot read/change each other's connection,
   SSM credential, operation, order, tracking or label, including worker/callback paths.
4. A quote remains bound to its account, origin and parcel allocation; expired
   quotes, partial fulfilments, price changes and unsupported postcodes are handled.
5. A booking timeout after remote success plus duplicate requests creates one
   purchase; unsupported reconciliation stays unknown and blocks a second purchase.
6. Duplicate/out-of-order/forged webhooks and simultaneous polling preserve one
   correct state transition/notification; partial delivery is not complete delivery.
7. SSM/KMS denial, callback replay, token expiry, interrupted setup, writer/DB
   partial failure and refresh races fail closed and recover visibly.
8. Disconnect stops purchases, preserves historical account binding and explains
   whether authorized in-flight tracking continues. Refund refusal is not success.
9. A second contract fixture adapter passes the same canonical suite without
   adding checkout/order UI branches. Existing managed and manual delivery work.
10. Real provider staging evidence proves quotes, create/label/book, tracking,
    cancellation and billing behavior actually claimed; unsupported features are hidden.
11. Two merchants with different origins use distinct provider account bindings;
    changing one address cannot change the other merchant's pickup settings.
    A second warehouse requires its own verified Shippit account/key; a request
    cannot silently use the first warehouse's account to ship from a new origin.

Release order: schema/compatibility expansion → private dev adapter and synthetic
fixtures → verified provider staging → selected consenting development merchants →
production release with named approval. Schema migration execution, credential
migration/rotation, production rollout, revocation/deletion and live rollback are
separate approval-governed actions. Keep tracking running when disabling new
bookings. A code rollback cannot undo postage purchases; reconcile/compensate them.

## 11. Open decisions and ownership

| Decision | Owner | Required before |
| --- | --- | --- |
| Shippit partnership, delegated onboarding/key issuance, direct billing and scope terms | Product owner + provider partnerships | Calling onboarding automatic or enabling partner provisioning |
| Final provider choice using qualified coverage/cost/reliability evidence | Product owner + platform engineering | Public provider commitment |
| Control-plane writer trust boundary and exact tenant-read policy | Security + platform engineering | Any tenant SSM credential write/read rollout |
| Multi-location account model and webhook coexistence | Platform engineering + provider | Production setup or remote settings synchronization |
| Billing API/refund availability, tax/surcharge semantics and financial retention | Finance/product + provider | Automated delivery-charge reconciliation |
| Provider signature/idempotency/replay limits and sandbox scope | Adapter owner + provider | Booking/webhook certification |
| Data processing/residency, retention and support responsibilities | Product/legal + platform engineering | Production personal-data processing |

Public API documentation alone does not resolve these gates. Implement the
canonical contracts, security boundary and setup states while partnership work
proceeds; activate only the provider capabilities supported by evidence.
