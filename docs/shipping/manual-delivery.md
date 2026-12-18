# Manual delivery release

`manual_delivery` is exposed in delivery settings and supported-provider metadata.
Its deployment setting is `MANUAL_DELIVERY`; the application fallback is `true`.
AWS sets the flag to `false` for deployments with the merchant credential
service. Manual delivery remains available. Automated rates require an active
store connection and a carrier that can quote the shipment. Development and
production use separate AWS accounts. Production changes take effect only
after promotion.

When enabled:

- Shipping settings show delivery prices and the merchant's own courier list,
  without provider credentials or the switch to automated couriers.
- Checkout uses only enabled merchant-priced delivery options. Existing options,
  currencies and free-delivery thresholds are preserved; no price or free option
  is invented when a store has not configured delivery.
- Orders show manual courier/tracking entry and manual delivery completion. A
  legacy carrier-priced order can use this path if it has no active shipment;
  its historical carrier choice and shipping charge are not rewritten.
- Automated label creation, label retrieval/email, pickup and tracking refresh
  are rejected before credentials are resolved. Tracking workers are not started,
  provider webhooks cannot overwrite manually recorded status, and the
  cancellation resolver refuses carrier access. Existing carrier settings
  are retained for a future verified rollout and not returned to the settings UI.
- Previously booked carrier shipments remain visible; their provider booking is
  not silently converted, voided or duplicated. Merchants can record dispatch
  and delivery status manually; booking changes remain with the courier. Manual
  tracking edits apply to own-delivery shipments.

Merchants arrange and pay for physical delivery themselves, then record the
courier and tracking number in Mark8ly and mark delivery complete when appropriate.
Configure at least one enabled delivery price and courier in Settings → Shipping.

The reported label failure was an upstream ShipEngine `401` rejection. The prior
adapter copied its raw JSON response into an error and the handler displayed it.
The fix removes the label response body from errors, classifies authentication
failures, and returns a bounded actionable message. It does not rotate or repair
the merchant's provider key. Manual mode prevents the failed request entirely.

Implementation is based on `main` at `f1219a352fe25587f03529e821778c4bace4e3e0`,
which matches the schema-163 development baseline. The unfinished managed-shipping
and Shippit work in the original checkout is preserved and excluded. There are no
schema migrations or production changes in this release. Site build inputs retain
the deployed filter that excludes operator credentials from infrastructure state.

Validation includes real local PostgreSQL tests for effective delivery mode,
checkout pricing without a carrier call, legacy order shipment creation and
replay rejection; component tests for hidden automation and manual delivered
status; ShipEngine error sanitization; affected Go tests/vet/build and admin
TypeScript checks. Live development acceptance is recorded in the PR/deploy result.

Local validation passed: four affected API/delivery suites with `-race`, real
PostgreSQL and serial fixtures; 26 admin component tests; admin TypeScript;
affected Go vet/build; build-input security test; CLI contract regeneration and
route-manifest check. A direct ESLint run could not start because the repository
has no ESLint 9+ flat configuration; no lint success is claimed.
