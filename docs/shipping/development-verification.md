# Managed shipping verification

Verified locally on 2026-12-13 on `feat/managed-shipping`. These results cover
provider-contract simulations; they do not establish live carrier acceptance.

## Passed checks

- Marketplace API: `go build ./...`, `go test ./...`, and `go vet ./...`.
- Race checks: `go test -race ./internal/shipping/... ./internal/carriersecrets`.
- Real isolated PostgreSQL integration checks:
  `go test -tags=integration -p 1 ./internal/shipping/... ./internal/handlers/storefront ./internal/handlers/admin ./internal/handlers/public -count=1`.
  This includes checkout repricing, persisted connection selection, label PDF
  access, tracking replay, and tenant/store isolation.
- Admin: focused settings, label-panel and connection-helper tests; `npx tsc --noEmit`;
  focused lint with `eslint.hooks.mjs`.
- Storefront: `npx vitest run lib/shipping-display.test.ts` (10 passed), and
  `npx tsc --noEmit`.
- Infrastructure: `node --test infra/aws/scripts/shipping-connections.test.mjs`
  (3 passed).
- CLI: `GOWORK=off go test ./...`.
- Whitespace: `git diff --check`.

## Shared development status

No runtime deployment or shared database migration has been performed.
The verified development account is `737498657979`, region `ap-south-1`.
A read-only migration task reported `version=163 dirty=false`.
Migration 199 widens `orders.shipping_service` to text with a 5-second lock timeout;
its application to shared development is awaiting explicit owner approval.

Full-stack previews include unrelated legacy origin-security resource removals.
Deployment must preserve those resources. The final restricted deployment preview
has not yet been established as safe. No production change or merge is authorized
by these local test results.

## Remaining acceptance

Deploy the reviewed artifacts after migration approval, then exercise the AU and
India store journeys on shared development. Record the deployed commit/artifact,
migration result, synthetic order IDs, watermarked label downloads, status updates,
worker processing and failure/refusal checks. Real ShipEngine and Delhivery sandbox
acceptance requires separately configured provider accounts.

Before real ShipEngine activation, verify external shipment identifiers for
multiple warehouse labels belonging to one order against the provider's uniqueness
requirements.
