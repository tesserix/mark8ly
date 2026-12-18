# ShipStation validation — 19 December 2026

**Decision: live fulfillment remains unverified.** A shopper paid in Stripe sandbox and a merchant exported the order to a live ShipStation account. No label was purchased and no parcel was dispatched.

For the merchant procedure, see [Configuring Shipping](../../apps/admin/content/help/shipping.md). For customer checks, see [Orders and shipping](../../apps/admin/content/help/customer-support-kb.md#orders--shipping) and [Order Management](../../apps/admin/content/help/orders.md).

## Deployed store evidence

[Mark8ly order M-NEW-261218-00151](https://new-demo-store-admin.dev.mark8ly.com/orders/86155ca7-6d2c-46c9-b39b-2766b400b77d) matched [ShipStation shipment se-1039938511](https://ship4.shipstation.com/orders/awaiting-shipment/order/02830221-18ef-56f1-a540-b38180a4742d/active/1039938511) after **Send paid order to ShipStation**. ShipStation showed one shipment awaiting dispatch. The export required a merchant action. The reviewed code calls the export from an admin handler. We found no payment-triggered export in that revision.

| AUD | Storefront and admin | ShipStation |
| --- | ---: | ---: |
| Everyday Ceramic Mug × 1 | 24.00 | 24.00 |
| Express demo delivery | 14.95 | 14.95 |
| Tax | 3.90 | 3.90 |
| Paid | 42.85 | 42.85 |

Stripe sandbox also confirmed A$42.85. ShipStation's **Total** showed A$38.95, the sum before tax. The SKU, quantity and Sydney destination matched. ShipStation showed 400 g, **Requested: Not Specified**, no payment date, a partially verified destination and no selected service. The express promise of 1–2 business days was visible in Mark8ly. No postage amount was quoted.

**Blocker.** ShipStation required wallet activation to display rates. Its verification dialog returned HTTP 403. The same user had Administration checked and MFA enabled. General settings loaded. The precise reason for the refusal remains unknown. ShipStation had no origin and Mark8ly had a sample warehouse. Use a genuine pickup and return location for live shipping.

## Isolated verification

Tests ran on the separate ShipEngine development worktree at commit `c01054aa` using an isolated PostgreSQL 17 database, simulated carrier responses and captured mail. These tests do not establish which build is deployed or whether real mail arrived. The primary checkout previously failed to compile the shipping package with local Shippit and Delhivery changes.

38 top-level tests passed across seven packages with no skips. They cover checkout selection, label PDF access and isolation, repeated export, fulfillment, tracking replay, dispatch email gating and rendering, merchant new-order mail and missing receipt addresses.

An additional temporary Go test overlay called the tracking worker directly. Each scenario ran three times. All nine runs reproduced the following outcomes.

| Scenario | Shipment and order | Captured events |
| --- | --- | --- |
| Warehouse allocated, in transit twice, then delivered | Delivered and fulfilled | One dispatch email with matching tracking number, one receipt, one merchant in-app notification |
| No allocation, same scans | Delivered but unfulfilled | Same three events, including a potentially misleading merchant fulfillment alert |
| No allocation, first scan delivered | Delivered but unfulfilled | One receipt and one merchant notification. No dispatch email |

The order status remained confirmed in all three scenarios. The worker skipped manual courier records and stopped polling terminal shipments. The simulated in-transit scan was injected. The delivered response came from the provider simulator. These checks used serial replays and did not test concurrent workers, scheduler uptime, device push or inbox delivery.

**Open issue.** The single-shipment path for orders without allocations left fulfillment unfulfilled even with the order service attached. Recheck an affected order's allocations before acting. Do not buy another label to correct its status.

## Reproduction and remaining acceptance checks

Run from `services/marketplace-api` on the tested revision. Use only a disposable, migrated test database. The test fixtures clear tables. Point TEST_DATABASE_URL at that isolated database. The temporary overlay was a diagnostic and is separate from this repository suite.

```sh
go test -tags=integration -p 1 ./internal/shipping/... ./internal/handlers/storefront ./internal/handlers/admin ./internal/merchantmail ./internal/orderdoc ./internal/notification -run 'ShipStation|ShipEngine|SimulatedCheckout|SimulatedLabel|TestCreateShipment_|TestCreateShipmentRequiresPayment|TestNewOrderMailer|ShipmentDispatched|SendReceipt_EmptyRecipient|TestEmit_' -count=1 -v
```

To repeat the additional checks, start with TestSimulatedLabelAndTrackingPersistThroughRealHandlers. Attach the order service, a capture mailer and the database notification service. Create the same shipment with and without a warehouse allocation. Run RunTrackingSync for each scan in the table and again after delivery. Compare the shipment, order fulfillment, shipment_delivered event count, mail recipients, tracking number and store-level order_fulfilled notification. Expect one delivery event per shipment.

1. Resolve wallet verification, validate the warehouse and recheck carrier availability in Mark8ly. Compare a fresh carrier quote with checkout after fees, discounts and tax.
2. Use a controlled customer inbox and a merchant account with alerts enabled. Use a real authorized destination for any physical shipment. Search ShipStation before initiating export to distinguish automatic and manual behavior.
3. Record the service and quote. With explicit spending approval, generate a single label. Verify tracking in both systems and compare the label cost separately with the customer charge.
4. Allow the deployed worker to run without a manual refresh. Compare each scan with the customer timeline, merchant view, email headers and notification timestamps. Check the final receipt, fulfillment and delivery on every parcel. Record any missing or duplicate messages.
