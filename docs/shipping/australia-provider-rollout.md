# Australian store shipping setup

A provider flag controls which stores may connect an account. Each owner or admin must still connect the store's own account. An Australian origin does not guarantee a rate for every destination. Keep manual delivery available while testing.

## Development

1. Open [New Demo Store shipping](https://new-demo-store-admin.dev.mark8ly.com/settings/shipping). Check the selected store and the Australian warehouse under **Ships from**. Confirm the street, suburb, state, postcode and country in the provider portal. Use a physical SKU with positive packed weight, dimensions and price.
2. Open **Your delivery partners**. For Shippit follow [the staging setup](shippit-staging.md). For Easyship follow [the merchant guide](../../apps/admin/content/help/easyship.md) in sandbox mode. Keep the live toggle off. Use each provider's masked field. Never share credentials or copy a connection between stores.
3. Reload Shipping. Confirm **Connected · staging** and the intended pickup for Shippit. Select **Set up tracking updates** once. Confirm the webhook is configured. Check Easyship shows test mode. Keep both manual options enabled.
4. Open the [development store](https://new-demo-store.dev.mark8ly.com/) in a clean guest session. Add one stocked 400 g mug. Enter a synthetic Australian address, selecting Australia before the state. Wait for the rates. Confirm Shippit staging and Easyship sandbox appear alongside manual options.
5. Test one order per provider using Stripe Sandbox only. Compare the selected delivery charge, tax and total in checkout, the paid confirmation and Admin → Orders. Record the service and currency. Check the carrier fee independently. Free shipping, handling fees and tax can make the buyer charge different from postage.
6. For Shippit, open the paid order and choose **Create shipping label**. Verify the customer's service. Select **Approve & generate label** once. Match the Mark8ly order UUID against the Shippit order reference. Check one booking, the expected courier, the label PDF and matching tracking number. **Mark fulfilled** alone does not book postage.
7. For Easyship, [export once and verify the draft](easyship-validation.md). Match the M8- reference in the correct environment. Export creates an unpaid shipment. Manage postage and tracking in Easyship. A sandbox sample PDF does not validate live delivery.
8. Keep the customer order and admin order visible. Request a staging scan from Shippit if necessary. Compare provider state, saved shipment status and both pages. The webhook triggers a provider lookup. Visible pages refresh stored Shippit status every five seconds. Provider processing can add delay. Test a duplicate notification and check another store cannot see the shipment.

## Recovery

- Missing rates — check state after changing country, warehouse, package data, enabled carriers, currency and account mode.
- Unconfirmed label — stop and look up the order reference in Shippit. A new order can exist even though no booking was made. Check the store-scoped command and tracking number. Resume the unchanged order only when the command is `created` or `labelled`. Never replace it with another shipment while creation or booking is uncertain.
- Missing updates — compare the provider tracking page and the admin **Refresh tracking** action. Confirm webhook registration, delivery and correct connection. Do not paste a callback header, signed PDF link or raw payload into a ticket.

## Production approval

1. Verify development booking, downloadable label, status change on both pages, cost reconciliation and store isolation. Check [Easyship validation limits](easyship-validation.md).
2. Review the exact tested commit and Australian provider flags. Shippit currently has a single-store staging guard. Do not copy its key, callback or test configuration into production. Live support needs a separate live connection and production webhook for each participating store.
3. After explicit production approval, use **Promote production** for the verified development commit and obtain the required environment review. Check an existing and a newly onboarded Australian store as owner, plus a non-Australian store and a role without setup permission.
4. Each participating store verifies its own live pickup and credentials. Confirm quotes before any separately authorized paid booking. Keep unrelated countries and delivery methods unchanged. India is outside this Australian rollout.

## Tracking a Shippit parcel

1. In **Settings → Shipping**, confirm the correct store, pickup and Shippit connection. Choose **Set up tracking updates** and confirm that the webhook is configured.
2. In **Orders**, open the booked order and check the courier and tracking number. **Ready for courier pickup** means the parcel is awaiting collection by the courier. The buyer should wait for the next scan.
3. The buyer opens their order confirmation link and checks the shipment above the timeline. The tracking number opens the carrier tracking page. Neither browser needs the merchant API key.
4. When a webhook arrives, Mark8ly verifies the connection and order reference and reads the order and `GET /api/3/orders/{tracking_number}/tracking` over HTTPS from the server. Both visible order pages poll Mark8ly every five seconds. The background sync also checks open shipments. Timing depends on the carrier scan and webhook delivery.
5. If a scan appears late, use **Refresh tracking** on the existing shipment. Compare its latest status with the tracking page. Do not book again. The timeline records new mapped transitions, including pickup readiness and shipment cancellation. It does not replay older scans or display every provider message. A shipment cancellation does not cancel the customer order.
