# Easyship sandbox validation

Follow the [merchant guide](../../apps/admin/content/help/easyship.md) on a development store with test payments. Use a dedicated connection and the [Easyship sandbox](https://developers.easyship.com/docs/sandbox). Never include credentials, signed links, addresses or raw requests in evidence.

## Verify the contract

1. Check the API connection's sandbox permissions for rates and shipment read/write. Save the test configuration as store owner. Reload to confirm secure storage.
2. Quote one stocked item from one warehouse. API version 2024-09 requires parcel items, category or tariff classification, positive customs value and box dimensions. Missing data produced HTTP 422 during testing. Use the item_categories endpoint to check slugs. The sandbox returned three AUD rates for the corrected Australian sample.
3. Compare the selected service and price at checkout with the paid order. Check that a changed cart or invalid service cannot bypass repricing. Test international destinations separately for each intended origin and currency.
4. Export once. Verify the provider ID and M8- reference on reload and compare with a sandbox shipment lookup. Stop before postage or dispatch. If the result is uncertain, reconcile the reference before any retry.
5. Check that another store cannot retrieve the connection or export the order. Never use production credentials to troubleshoot sandbox failures.

Rapid sandbox calls returned HTTP 429. Mark8ly retries a rate request or lookup once after a delay. Shipment creation is never automatically retried.

## Development evidence on 19 December 2026

The Go client received HTTP 406 until it explicitly sent `Accept: application/json`. The corrected client received three sample rates. The saved connection showed Active TEST MODE after reload.

One Australian checkout offered two DHL services via Easyship. The buyer selected Domestic Express. Mark8ly confirmed a Stripe sandbox payment of A$66.20 including A$24.00 merchandise, A$36.18 delivery and A$6.02 tax. A read-only lookup by platform order number returned exactly one matching shipment with the same provider ID, delivery postcode, one 0.4 kg parcel, DHL Domestic Express and label state `not_created`. The order remained unfulfilled. No live routes, label purchase, pickup or tracking were tested.

### Separate sandbox label check

The regular dashboard had an empty To Ship list. A sandbox GET by platform order number found one draft. With sandbox scope `public.label:write`, we called [Create Label](https://developers.easyship.com/reference/shipment_labels_create) once on that existing shipment, retaining the selected courier. HTTP 201 returned a PDF label and packing slip. A fresh [Get Shipment](https://developers.easyship.com/reference/shipments_show) with `format=PDF&label=A4&packing_slip=A4` confirmed `generated`, one simulated tracking record and pickup `not_requested`. This separate API test did not mark the Mark8ly order shipped.

The packing slip matched the reference, recipient, destination, origin, SKU, quantity and merchandise value. The label was an illustrative DPEX sample for Singapore. Rendering the retrieved PDF produced the same sample. Verify the service and destination against the sandbox shipment data. Live label correctness remains untested.
