# Provider contracts and development simulations

Reviewed 2026-12-18. These simulations exercise Mark8ly's existing HTTP adapters;
they are not provider sandboxes, carrier certifications or production acceptance.

## Sources read

The ShipEngine connection uses [ShipStation API V2](https://docs.shipstation.com/getting-started)
at `https://api.shipstation.com/v2` for every shipping operation.

- [OpenAPI specification](https://docs.shipstation.com/_bundle/apis/@shipstation-v2/openapi.yaml)
- [Authentication](https://docs.shipstation.com/authentication) and [sandbox limits](https://docs.shipstation.com/sandbox)
- [List carriers](https://docs.shipstation.com/list-carriers) and [rate shopping](https://docs.shipstation.com/rate-shopping)
- [Create labels](https://docs.shipstation.com/create-labels) and [download PDFs](https://docs.shipstation.com/download-labels)
- [List labels](https://docs.shipstation.com/list-labels) and [tracking](https://docs.shipstation.com/tracking)
- [Returns](https://docs.shipstation.com/return-labels) and [voids](https://docs.shipstation.com/void-labels)

Delhivery's official public developer portal publishes the request field tables
and examples on these routes. The legacy ReadMe host returned 403; the current
portal's public documentation pages and their published assets were readable.

- [Manifest](https://one.delhivery.com/developer-portal/document/b2c/detail/order-creation)
- [Charges](https://one.delhivery.com/developer-portal/document/b2c/detail/calculate-shipping-cost)
- [Tracking](https://one.delhivery.com/developer-portal/document/b2c/detail/order-tracking)
- [Forward lifecycle and status pairs](https://one.delhivery.com/developer-portal/document/b2c/detail/package-lifecycle1)
- [Packing slip](https://one.delhivery.com/developer-portal/document/b2c/detail/generate-shipping-label)
- [Pickup](https://one.delhivery.com/developer-portal/document/b2c/detail/pickup-scheduling)
- [Warehouse creation](https://one.delhivery.com/developer-portal/document/b2c/detail/warehouse-creation)
- [Cancellation](https://one.delhivery.com/developer-portal/document/b2c/detail/order-cancellation)

Response variants already captured by the repository's adapter regression tests
are retained, including Delhivery's JSON packing-slip envelope and HTTP-200 XML
cancellation outcome. Fixtures cover the subset Mark8ly calls, not every provider
field, international customs, COD collection, freight, or production latency.

## Contract differences exercised

| Operation        | ShipEngine                                                             | Delhivery                                                            |
| ---------------- | ---------------------------------------------------------------------- | -------------------------------------------------------------------- |
| Authentication   | API-Key header, TEST_ for sandbox                                      | Authorization: Token header                                          |
| Quote            | POST /v2/rates, carrier_ids, native shipment JSON                      | GET /api/kinko/v1/invoice/charges/.json, md/ss/cgm/o_pin/d_pin/pt    |
| Create           | POST /v2/labels, carrier_id and service_code                           | POST /api/cmu/create.json, format=json and form-encoded data         |
| Payment spelling | Not applicable                                                         | Manifest: Prepaid; quote query: Pre-paid                             |
| Tracking         | Resolve label, then GET /v2/labels/{id}/track                          | GET /api/v1/packages/json/?waybill=...                               |
| Status           | NY/IT/DE/EX plus description for out-for-delivery                      | UD/Manifested, UD/In Transit, UD/Dispatched, DL/Delivered            |
| Label            | Native label-download shape, authenticated Mark8ly proxy in simulation | Packing-slip JSON points to PDF download                             |
| Cancel           | PUT /v2/labels/{id}/void; approved=false is failure despite HTTP 200   | POST /api/p/edit; inspect XML Success/Failure despite HTTP 200       |
| Pickup           | No pickup capability advertised by current adapter                     | POST /fm/request/new/, warehouse/date/time/count, duplicate response |

Delhivery UD is the normal undelivered forward journey, not an exception by
itself. DL/RTO is a return to sender and must not be treated as buyer delivery.
Warehouse names are case-sensitive; platform names use warehouse UUIDs to avoid
collisions. Pickup is per warehouse, not per waybill. Charges are estimates.

## Country and environment scope

Mark8ly currently enables ShipEngine for AU, CA, DE, ES, FR, GB, IE, IT, NL, NZ,
and US, and Delhivery for India domestic. This is our origin-country routing;
actual routes require the account's connected carriers, services and currency.
It does not mean either provider can originate every shipment in every country.

The ShipStation API sandbox supports UPS, FedEx and USPS regardless of the account
country. It does not simulate tracking or provide sandbox webhooks. The AU fixture
therefore demonstrates an Australia Post-shaped contract, not verified Australia
Post sandbox support. The India fixture demonstrates Delhivery's documented API
contract without claiming staging-account acceptance.

## ShipStation V2 compatibility

Mark8ly keeps the `shipengine` provider ID, managed account names and existing
`ship:v1:` selection encoding. The latter versions Mark8ly’s checkout data.
The resolver sends every request to V2, including lookups for older orders.
Existing standalone ShipEngine API keys work on V2. Test mode requires a
`TEST_` key. ShipStation web app accounts alone have no sandbox.

Discovery uses GET /v2/carriers. Quotes add shipping, insurance, confirmation
and other charges once. Invalid rates, disabled carriers and mixed-currency
charges are excluded. A completed purchase must identify the label and tracking
number. If completion is uncertain, check the ShipStation account before
retrying to avoid duplicate postage. Tracking, voids and returns require a
unique match from GET /v2/labels by tracking number. Return labels use
POST /v2/labels/{id}/return with the carrier’s default billing policy.

## Simulation behaviour

The deployment manifest is `infra/aws/shipping-connections.json`. Development uses
`mark8ly_mock_shipengine` for every active store country and `mark8ly_mock_delhivery` for IN. Production
has no configured platform accounts, and both boot and deployment validation
refuse production simulations. Platform connections cannot be modified/deleted
by merchant API calls. They coexist with merchant account connections and manual
delivery options. Enabled domestic delivery prices and eligible carrier
quotes coexist in both saved shipping modes. Manual-only deployments still
suppress carrier access. The store's manual minimum waives manual fees at
or above the threshold. Courier fees follow each connection's own settings.
A default warehouse is required for carrier quotes.
Outside AU and US the ShipEngine simulator uses a fictional domestic service
in the origin currency. This does not expand real carrier eligibility.

No API credentials are needed or minted. The fixture selector in a simulation
reference grants no API access. A dedicated HTTP RoundTripper refuses every host
except its own `.invalid` simulation host: there is no real-network fallback.
Malformed native requests are rejected. PDFs are valid 4x6 documents stamped
NOT VALID FOR SHIPPING, contain no customer data and have no usable barcode.

Tracking IDs start M8SIM and encode creation time, so Lambda cold starts do not
reset them. Happy-path status advances at 1, 2 and 3 minutes from pending through
in_transit, out_for_delivery and delivered. This timing is a test driver, not a
carrier delivery estimate. Real adapters, shipping repositories, order events,
label download authorization and the existing tracking poller process the result.

Configured adverse scenarios: rate-limit (429 with Retry-After), unauthorized,
invalid-address, unserviceable, provider-error, cancel-denied, warehouse-missing,
duplicate-pickup, exception, delivered. Some scenarios apply only to operations
the provider exposes. Scenario changes are operator-owned deployment metadata.
Transport tests use an injected clock; live dev tests can refresh tracking or
wait for the existing 2-minute worker poller.

## Dev acceptance checklist

- New and existing stores in active markets see permanent, clearly labelled simulation shipping.
- Add a pickup warehouse and a weighted product, then place a synthetic order.
- Verify checkout reprices the selected account/carrier/service, and cannot
  substitute another account or service when the choice disappears.
- Approve a label on the order, download the watermarked PDF, refresh tracking
  through the simulated lifecycle, and confirm one delivery event on replay.
- Test cross-store label denial, merchant-account coexistence, own delivery,
  removal denial, carrier failures and cancellation refusal.
- Test Delhivery warehouse registration, packing-slip download and pickup.
- Record deployed Git SHA, artifact hash, account/region, exact functions, migration
  result and test order IDs. Keep production unchanged until separate acceptance.
