# Connect Shippit staging in New Demo Store

This pilot uses one store, one Australian warehouse and one Shippit staging account. Use a separate merchant account and key for each independent seller and pickup location. Buyers do not need a Shippit account.

The development pilot is enabled for New Demo Store only. Production is disabled. The Shippit card appears only when the store is Australian and the server returns `shippit_manual_setup: true`. If the card is missing, check the selected store and environment. The [deployment flags](../../infra/aws/shippit-manual.json) control setup and fulfilment separately.

## Connect the store

1. As the store owner, open [Shipping](https://new-demo-store-admin.dev.mark8ly.com/settings/shipping). Under **Ships from**, check your warehouse address, including the unit, suburb, state and four-digit postcode.
2. Under **Your delivery partners**, expand **Shippit → Set up Shippit**. Open [Shippit staging](https://app.staging.shippit.com/), activate your staging profile and enable a domestic carrier. Open **Settings → Integrations → API keys**. If you see **Billing Settings**, ask Shippit support for staging access or approved test payment details. Never use a live card in staging. After verification, return to **API keys**. Skip **App integrations**. The Klaviyo key field is for marketing events. Shippit Connect has no Mark8ly option and a parallel CSV import could duplicate orders.
3. Select **Choose pickup location**, match the warehouse to the Shippit pickup address and select **Continue to API key**. In the staging portal open **Settings → Integrations → API keys**. Use **Create new API secret** with Retrieve Quote, Create an Order, Get Label Information for an Order, Book Order, Get Merchant Settings, Download Label, Get Order, Get Webhook and Create Webhook. Enter the staging key directly into the masked field in Mark8ly and select **Verify and connect**. Never paste a key into chat, tickets or a command line.
4. Wait for **Connected · staging**. If setup times out, refresh Shipping before resubmitting. A verified-only account cannot quote or book. If verification fails, check the key environment and the exact pickup address.
5. Choose **Set up tracking updates**. Mark8ly checks existing subscriptions before registering one mapped webhook. The account must have permission and a free slot among Shippit's six webhooks. Existing subscriptions are preserved. If settings conflict, review them with the owner. Avoid creating a second webhook manually. A configured subscription still needs a test event to prove delivery.
6. Keep manual options enabled alongside the connected courier. Use the [storefront](https://new-demo-store.dev.mark8ly.com/) with a weighted physical product, synthetic Australian recipient and test payment. Choose the quoted courier and service and confirm the quoted service and total. If rates are missing, check the carrier status, warehouse, address, weight and coverage. Keep other working delivery methods available.
7. Open **Orders** in admin. Choose **Create shipping label → Approve & generate label** once for the paid order. Compare courier, service, tracking number and label with Shippit. If the label is pending, retry the existing operation. If creation or booking is uncertain, check the existing order in Shippit before another attempt.
8. Verify a real staging tracking change in both systems. The webhook only triggers a lookup. Shippit may require support to produce a test scan. Test an unrelated reference and confirm no other store receives a tracking change or notification.

## Isolation and recovery

A single admin route handles connection-specific URLs. A write-only custom header is derived from the staging key with HMAC-SHA256 over a versioned purpose and fixed-length tenant, store, warehouse and connection IDs. It authenticates a connection, not the request body. The public proxy drops everything except tracking number and merchant reference before forwarding the event and proof. The API verifies the proof, matches a booked command and shipment in the same tenant, store, connection and order, then reads canonical tracking from Shippit. Stale and duplicate status writes use a conditional database update. The existing tracking poller covers missed callbacks.

The [webhook API](https://developer.shippit.com/api_guide/webhook.html) masks existing custom header values. A settings match cannot prove a previously saved header still works. Check delivery before relying on push events. Account-wide callbacks cannot be used to separate sellers on a shared merchant key. Shippit [authentication](https://developer.shippit.com/dev_guide/using_apis/authentication.html) scopes each key to one store location. Keep production off until separate live access, billing and carrier acceptance are approved.

## Key ownership

Migration 000207 reserves a one-way SHA-256 fingerprint of the verified key per environment before storage in SSM. A unique constraint prevents reuse in another store, including another store under the same tenant. A failed or ambiguous credential write retains the reservation for investigation. Existing connections without a reservation require reconciliation before adding stores. A fingerprint identifies the key, not a stable merchant account. A newly issued key for the same merchant cannot be distinguished from another account using the documented merchant response. Verify the merchant in the staging dashboard before expanding beyond the demo store.

For the two-provider checkout test, status checks and recovery steps, see [Australian store shipping setup](australia-provider-rollout.md).

## After booking

1. Open the paid order in Mark8ly. The tracking number links to the public tracking page. Use **Download label** for the PDF. Do not forward the document URL.
2. A booked shipment moves from **New Orders** to [Track](https://app.staging.shippit.com/fulfilment/track_orders). Match the order reference with the Mark8ly order ID. The customer order number and the carrier consignment number are different identifiers.
3. **Ready for pickup** means the shipment is awaiting collection or drop-off. It has not reached the recipient. Check the parcel and amount against the selected rate. Shippit may use a satchel weight above the item weight.
4. The customer sees tracking under **Delivery timeline**. Both pages check stored status every five seconds when visible. Webhooks trigger a server-side lookup and the worker checks open shipments every two minutes. If updates stall, select **Refresh tracking** and compare the latest scan. No scan means no new movement.
5. New requests include product title, SKU and quantity. Shippit [does not allow updates to labelled orders](https://developer.shippit.com/api_guide/orders.html#update-an-order). Do not rebook an existing shipment to add product details.
6. For an uncertain result, check the Shippit command state and the store audit log for `shipment.shippit_transition`. The audit metadata contains only the previous and next state. The same request resumes the stored operation. A changed request or ambiguous remote creation requires review.
