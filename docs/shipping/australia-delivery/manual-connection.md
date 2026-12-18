# Shippit manual connection implementation

Date: 2026-12-13. Status: implemented locally, disabled, not deployed or provider-certified.

This supersedes automatic account provisioning for the agreed initial journey.
Merchants create their Shippit account themselves, complete Shippit's activation,
billing and carrier prerequisites, and obtain the key from Settings → Integrations → API keys.
Mark8ly never requests the merchant's Shippit password or billing card details.

## Merchant experience

Australian stores see a Shippit partner card in Settings → Shipping. Its setup
section includes the provider signup, staging portal and API-key documentation.
A store owner selects an existing pickup warehouse and enters the staging key in
a password field. The form is available only over HTTPS. The field is cleared on
submission, including failed submissions. No key is returned by the API or saved
in browser storage. The key field and form opt out of analytics capture.

One connection is supported per store, bound to one pickup warehouse. Different
stores and tenants use different keys and parameter references. Multiple Shippit
accounts for multiple warehouses within the same store are a later extension to
the existing `(store_id, provider)` uniqueness contract. This first implementation
supports one full-order fulfilment per store/order. A changed or split fulfilment
request is refused rather than creating a second purchase.

The card distinguishes **Verified · fulfilment not enabled** from **Connected ·
staging**. `FULFILMENT_ENABLED` controls readiness for newly provisioned connections.
Previously verified connections are not silently activated by a feature-flag
change; they require a reviewed activation procedure. Production and live-mode
keys remain disabled pending real provider acceptance. A stored key alone does
not certify booking, carrier access, billing readiness or serviceability.

Shippit bills delivery charges to the merchant's provider account. Mark8ly's
existing customer payment integration remains separate. This implementation does
not add provider payment APIs, automatic delivery-charge reconciliation, webhooks,
self-service key replacement or destructive disconnection. Disconnect/retirement
requires review so existing shipments retain access to their key.

## Credential path and access

`POST /api/v1/admin/stores/:storeId/settings/shipping/shippit/connect`
requires the existing authenticated store context plus tenant-owner permission.
The legacy generic settings-write endpoint refuses Shippit credentials.

1. The API validates the warehouse within the current tenant/store and creates a
   random, two-minute provisioning grant containing metadata only.
2. It submits the grant ID and key over IAM-signed HTTPS to a dedicated private
   provisioning function. The function URL requires AWS IAM authorization; browser,
   storefront and worker roles cannot invoke it. Direct Lambda invocation is excluded
   from the application's invocation grant.
3. The provisioner rechecks the tenant's owner membership, store ownership/country,
   warehouse ownership/archive state and grant expiry, then atomically claims the
   grant. A unique partial index prevents two active provisioning operations for a
   store. It verifies `GET /merchant` against the selected warehouse address.
4. A dedicated control-plane writer assumes a session limited to one derived SSM
   parameter. It writes a standard KMS-encrypted `SecureString`, with overwrite
   disabled. Ordinary API/site/worker roles never receive `ssm:PutParameter` or
   `ssm:DeleteParameter`.
5. The database receives only the immutable SSM reference. A post-write DB failure
   or ambiguous storage outcome retains reconciliation state and blocks another
   provisioning attempt until reviewed; no existing key is overwritten or deleted.

Parameter format:

```text
/mark8ly/development/tenants/<tenant-id>/shipping/<store-id>/<warehouse-id>/shippit/test/<grant-id>/api-key
```

Consumers verify that the reference belongs to the configured tenant/store/warehouse
before resolving it. Read sessions permit only that parameter, with KMS access
restricted to SSM and its parameter encryption context. The control-plane base IAM
policies cover only this Shippit subtree, never `/mark8ly/*`. Session policies narrow
each operation to its exact resource. The grant generation is immutable.

HTTPS/TLS protects every external credential hop: browser → admin → API → private
provisioner; SDK calls to SSM and API calls to Shippit also use TLS. The trusted
backend necessarily holds plaintext briefly in memory to authenticate Shippit.
No credential is placed in environment files, Lambda environment values, source,
CLI arguments, response payloads, application logs or audit records. Transport and
provider failures return closed error codes, not raw response bodies. GORM logging
is silent in the provisioner. Shared structured logging redacts `api_key`, `apiKey`
and equivalent attribute names. Signed label URLs are not stored in shipment rows
or emitted in errors. Payload tracing must stay disabled for this endpoint.

## Fulfilment behavior

The adapter implements the existing Mark8ly `Carrier` and `LabelFetcher` contracts:

- Pickup-address verification and domestic AUD standard/express quotes.
- Creation using the selected courier/service, followed by label preparation and
  explicit booking through the existing staff shipment action.
- Label refresh/download through an authenticated Mark8ly endpoint. Document hosts
  are allowlisted, redirects are refused, PDF size/type are bounded, and the bearer
  key is never sent to the document host. The actual staging document host still
  needs confirmation with a real provider response before acceptance.
- Tracking through authenticated order lookup and provider events, mapped to current
  Mark8ly statuses. Existing workers poll open shipments every two minutes; manual
  refresh remains available. Unknown statuses do not invent delivery success.
- Cancellation through the existing cancellation integration, subject to provider
  eligibility. Cancellation does not assume a refund was issued.

A durable command is inserted before order creation or booking. An ambiguous
creation outcome cannot retry `POST /orders`; it requires reconciliation. Label
preparation can retry against the existing remote order. An ambiguous booking can
be recognized from an authenticated order's manifest; otherwise it stays blocked
for review. A replay of a booked operation reuses the same provider tracking number.
A unique remote-shipment identity and repository replay handling prevent duplicate
local shipment rows. A raw service name or foreign-provider selection is refused; the adapter
requires a Shippit courier/service selection before purchasing delivery. Config changes or changed request hashes require review.

## Persistence and rollout

The current feature branch previously expected marketplace schema 199; this change
adds [migration 200](../../../services/marketplace-api/migrations/000200_shippit_workflows.up.sql)
and raises its guard to 200. The migration adds metadata-only grants, durable
commands, uniqueness indexes and AU Shippit eligibility. Tenant IDs are external
platform identities and deliberately do not reference a local `tenants` table.

The currently deployed development release still expects schema 163. **Do not run
this branch's generic `migrate up` against shared development**: that would include
unrelated migrations 164–199. A compatible release/migration strategy must be
prepared and reviewed before live rollout. API, storefront and tracking workers
must all use a compatible schema and the new adapter/reader configuration.

[Infrastructure activation](../../../infra/aws/shippit-manual.json) remains false
for development and production. Production activation is rejected. The ordinary
app roles can assume only the tenant credential reader; only the private
provisioner can assume the immutable writer. Runtime IAM, private networking,
function URL authorization and SDK access still need an approved live preview/test.
Metadata purge ordering includes grants before warehouses and commands before
orders; its unit and database tests pass. Controlled SSM credential retirement
and reference capture during tenant deletion remain a launch requirement; the
application cannot delete these parameters.

The raw infrastructure `tsc` check is blocked by existing SST-platform/Pulumi type
errors and existing Cloudflare/image-transform declarations; no new-block errors
were reported. Infrastructure policy unit tests pass; this is not a successful
live infrastructure preview.

Live migrations require named approval under the repository's `AGENTS.md`. No
shared database migration or new cloud deployment was performed in this change.
The previously deployed quote-only pilot remains unchanged. No commit, push or
pull request was created.

## Validation evidence

Executed against owned local PostgreSQL on port 56573, with no provider credentials:

- Full migration chain applied to a separate disposable database: version 200,
  `dirty=false`. The full-chain check caught and corrected the external-tenant FK.
- `go test -race -p 1 -parallel 1 -tags=integration` passed for shipping,
  shippingconnect, carriersecrets, admin handlers, storefront handlers and logger.
  New fixtures use private rollback schemas. Initial minimal-schema broad tests
  failed for missing unrelated tables; a subsequent parallel full-schema run hit
  an existing fixture cleanup deadlock. The serial full-schema run passed.
- Targeted Shippit integration cases passed against real PostgreSQL: scoped grants,
  expiry/revoked owner/foreign warehouse rejection, encrypted immutable writes,
  retry recovery, changed-request refusal and local shipment replay.
- Targeted admin UI/API tests passed, including HTTPS enforcement, key-field clearing,
  setup documentation, owner-only behavior and suppression of echoed upstream errors.
- Admin `npx tsc --noEmit`, affected Go `go vet`, and API `go build ./...` passed.
- Five Node infrastructure policy/build-environment tests passed.
- CLI DTO contract and route manifest regenerated; `git diff --check` passed.

These are fixture and database tests. **No successful real Shippit creation, booking,
label, tracking or cancellation is claimed.** Shippit's staging account still
requires payment verification or provider-issued sandbox access before it supplies
a key. Real acceptance needs that key, a matching pickup warehouse, carrier-enabled
staging account, refreshed merchant authentication, approved migration/rollout,
and tests from two separate stores confirming isolation. Enter keys only through
the secure connection form once activated, never in chat or shell arguments.
