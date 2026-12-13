# Shippit development pilot

Date: 2026-12-13. This is an incremental verification pilot, not the completed
delivery specification. The owner authorized manual development deployment and
manual provider-key setup while automatic onboarding remains unqualified.

## Provider confirmation

The [public authentication guide](https://developer.shippit.com/dev_guide/using_apis/authentication.html)
documents per-account bearer keys and one location per account. The public API
guide documents existing-account settings, quotes, orders, labels, booking,
tracking and webhooks. No supported self-service merchant-account creation or
automatic key-issuance endpoint was verified. A private partner arrangement may
exist; its availability requires confirmation from Shippit.

The developer-only staging profile has been completed. Its platform survey was
answered “I don't sell online” because this integration account does not conduct
sales. This does not establish a supported signup path for live Mark8ly merchants.
The staging dashboard is active; the API-key screen explicitly requires payment
details before it will generate a key. No payment details were entered and no
provider API key was obtained during this work.

## Implemented verification API

`POST /api/v1/admin/stores/:storeId/settings/shipping/shippit/verify`

The existing web-admin authentication, tenant/store middleware and owner role
protect the endpoint. Settings remain web-only under the existing route policy.
CLI operation/schema and route manifests include the endpoint.

```json
{
  "warehouse_id": "33333333-3333-4333-8333-333333333333",
  "ship_to": {
    "line1": "3 Example Street",
    "city": "Darwin",
    "region": "NT",
    "postal_code": "0800",
    "country_code": "AU"
  },
  "items": [
    { "quantity": 1, "weight_grams": 500, "length_cm": 30, "width_cm": 20, "height_cm": 10 }
  ]
}
```

The warehouse identifier above is illustrative. The service loads the real,
non-archived warehouse with tenant and store predicates, derives an exact SSM
reference, validates the provider pickup address using `GET /merchant`, then
requests standard and express quotes separately using `POST /quotes`. Distinct
requests preserve service identity when a native response identifies only the
carrier. Weights/dimensions convert from grams/cm to kilograms/metres; postcode
strings preserve leading zeroes. Failed, zero, missing and invalid prices cannot
become selectable quotes. Provider responses and credential values are never
returned in errors. Requests have bounded size/time and do not follow redirects.

Successful responses explicitly report `scope: staging_quotes_only` and
`booking_enabled: false`. The adapter is not registered as a complete `Carrier`:
order creation, purchase/booking, labels, tracking, cancellations, payments and
webhooks are still to implement and certify. No storefront option or account
Connected state is advertised by this probe.

## Manual credential setup

The development operator completes any Shippit-required billing step, generates
the staging API key, and enters it directly into SSM as a KMS-encrypted
SecureString. Do not paste it into chat, source, fixture files, CLI arguments or
the Lambda environment. The exact pilot parameter path is:

`/mark8ly/development/tenants/<tenant-id>/shipping/<store-id>/<warehouse-id>/shippit/test/api-key`

Put only the parameter name in `infra/aws/shippit-sandbox.json`'s development
array. The deployment grants only `ssm:GetParameter` on those exact ARNs to the
admin API. No new application-role write/delete permission is added. The API
does not accept an arbitrary credential path or plaintext key, and the existing
SSM resolver requires a nonempty SecureString with no inline fallback for that
reference. Production activation is rejected in both infrastructure validation
and runtime startup checks. An empty allowlist returns explicit not-configured.

The parameter must contain a key for the selected warehouse's provider account.
A pickup-address mismatch fails verification; this endpoint never updates the
provider address. Each additional origin requires its own account/key mapping.
This operator-assisted pilot does not fulfill merchant self-service credential
submission or automatic account onboarding. The dedicated credential-writer
boundary in the specification remains future work.

## Development deployment scope

Verified AWS profile: `tesserix-development`; account `737498657979`; region
`ap-south-1`; cluster `mark8ly-development-ClusterCluster-hetksbrd`.

A read-only execution of the existing migration task with `migrate version`
reported `version=163 dirty=false`. The shipping feature branch requires schema
199, so it cannot be deployed wholesale without unrelated migrations.

The pilot deployment checkout is `/private/tmp/mark8ly-shippit-dev`, based on
the successful development revision `f1219a352fe25587f03529e821778c4bace4e3e0`.
Only the Shippit probe, its exact-parameter SSM reader, contracts/tests and
infrastructure wiring were copied onto that schema-163 revision. The deployed
targets were `MarketplaceAdmin,Admin`: the API and the admin CLI gateway's
operation whitelist must both contain the new operation. The existing development
email recipient allowlist was preserved. No database migration, production
rollout, credential rotation or shared resource removal was performed. Source
changes remain uncommitted; no branch was pushed or pull request created.

The successful SST preview covered API/frontend code, static assets, build
bookkeeping and cache invalidations. It contained no IAM, ECS, RDS or networking
changes. Existing static assets were retained (`purge=false`). A tested build
environment filter prevents operator credential fields from entering local
builder resource inputs; the deployment process supplied only a minimal
environment and kept AWS credentials in process memory.

`npx sst deploy --stage development --target MarketplaceAdmin,Admin` completed
successfully. Read-only verification on 2026-12-13 confirmed:

| Function | Last modified (UTC) | Code SHA-256 (base64) | State/update |
| --- | --- | --- | --- |
| `mark8ly-development-MarketplaceAdminFunction-erxrznhf` | 03:09:07 | `Ssq30dhuqAKbinPTta3egTDBx0zwb/35fM6Yszrv278=` | Active / Successful |
| `mark8ly-development-AdminServerApsouth1Function-badczddt` | 03:09:51 | `zfDcOy7MWA/ZigsqnlfYM5NSZw39vGBebSyMSO4dk5c=` | Active / Successful |

AWS IAM-signed API requests returned 200 for `/health` and `/ready`, both with
`{"status":"ok"}`. The new verification route returned 401 `unauthorized` without
merchant authentication. This confirms routing and the anonymous-access boundary;
it does not establish authenticated tenant or real provider acceptance.

`https://admin.dev.mark8ly.com/api/health` returned 200.
`https://admin.dev.mark8ly.com/api/cli/version` returned 200 with operation count
205, matching the deployed checkout's generated operations. The published CLI
version remains `1.0.0-dev.gf1219a352fe2`; the frontend reports the schema-163
revision plus `-dirty`. No unpublished CLI binary was advertised. The attempted
`new-demo-store-admin.dev.mark8ly.com/api/cli/version` check returned 404; only
the platform admin gateway is verified here.

The deployed credential allowlist is empty. No real Shippit credential has been
configured, and no successful live quote or authenticated merchant verification
is claimed. The installed merchant CLI session had expired (401).

## Executed validation

- Tests first failed for missing adapter/catalog/handler, then passed after implementation.
- Feature branch: `go test ./internal/shipping ./internal/carriersecrets ./internal/handlers/admin ./internal/routemanifest -count=1`: 484 tests passed at the initial checkpoint; rerun after final edits.
- Schema-163 pilot checkout: shipping, credential and admin package suites passed
  (457 tests at the checkpoint); race checks passed. `go vet ./...` and
  `go build ./...` passed. A final regression test confirmed SQL failures return
  503 while missing, foreign or archived warehouses return 404.
- `TEST_DATABASE_URL=<isolated localhost database> go test -tags=integration ./internal/handlers/admin -run TestShippitSandbox -count=1`: passed on an owned scratch PostgreSQL instance.
- Real warehouse SQL, actual handler, SSM resolver and native provider mapper
  exercised with synthetic tenants and provider/SSM fixtures. This establishes
  local boundary behavior, not live AWS/SSM or Shippit API acceptance.
- Infra sandbox and build-environment Node tests: three tests passed.
- CLI: `GOWORK=off go test ./...` passed in the isolated checkout.
- Admin CLI gateway: 222 Vitest tests passed; `npx tsc --noEmit` passed.
- Next.js builds completed through SST preview/deployment.
- `python3 scripts/cli-contract/generate.py`: regenerated nested wire schemas and CLI operation.
- Route manifest regeneration and checks passed; `git diff --check` passed.

## Remaining acceptance

1. Complete provider billing/key setup without disclosing credentials; configure
   the exact parameter and one authorized synthetic tenant/warehouse mapping.
2. Refresh the development merchant CLI session, call the verification endpoint
   and check real rates, origin mismatch and wrong-tenant denial.
3. Implement durable shipment intent/idempotency and the separate Shippit
   create/label/book steps before exposing purchasing. Then add tracking,
   cancellation, authenticated events and supported charge reconciliation.
4. Record real staging results for every capability claimed; maintain the
   distinction between provider billing and customer order payments.
