# Shiprocket for domestic Indian orders

The development pilot uses a simulated Shiprocket connection. It runs the shipping adapter against local responses and issues watermarked labels. No order is sent to Shiprocket, no pickup is booked and no postage is purchased. Production has no Shiprocket connection.

## Try it in development

1. Open an Indian store using INR. Under **Settings → Shipping → Ships from**, check that the default warehouse has an Indian address, a six-digit PIN and a phone number. The Australian New Demo Store is intentionally ineligible.
2. Under **Mark8ly shipping**, expand **Shiprocket · India domestic simulation**. Under **Your delivery options**, select **ShipEngine and connected couriers** or **Mark8ly couriers**, whichever appears. Stores with a real ShipStation account suppress simulated checkout rates.
3. On the storefront, add a physical product with a positive weight. Use synthetic recipient details and a domestic address. Choose **Simulation · Shiprocket** and a courier service. Confirm the price and pay using a test method.
4. Open the paid order under **Orders**. Keep the service selected at checkout. Generate a label and check the PDF watermark and simulated tracking number.
5. Refresh tracking. The simulated sequence progresses from pending to in transit, out for delivery and delivered at one-minute intervals. To check cancellation, use another pending shipment before the first minute ends.

## Deployment control

The Shiprocket entry under development in [shipping-connections.json](../../infra/aws/shipping-connections.json) enables the pilot. Remove that entry to turn it off through the normal deployment process. The deployment validator and backend require India, development, test mode and simulation. No Shiprocket API credential or IAM permission is needed. The catalog derives connection identity and default warehouse separately for each store.

## Prepare a future live test

[Shiprocket's API reference](https://apidocs.shiprocket.in/) warns that valid credentials affect real account data. We found no documented public domestic sandbox. The direct API client is separate from the deployed simulation. Only an explicit owner verification contacts the real API. Live checkout remains disabled.

1. Sign in at [Shiprocket](https://app.shiprocket.in/). Complete phone verification and any required merchant checks. Verify the pickup location and the domestic service you plan to use.
2. Open **Settings → API → Add New API User → Create API User**. Use a dedicated address different from the dashboard login. Grant only the modules needed. Start with pickup and serviceability access. Keep buyer details restricted until required.
3. Save the one-time credentials securely. In the development admin, open **Settings → Shipping → Shiprocket · India domestic simulation → Verify a real Shiprocket account** as the store owner. Select the Indian warehouse and enter the API email and password over HTTPS. **Verify and save** signs in and checks for exactly one verified pickup matching both address lines, city and PIN. It does not book shipping. A failed match leaves the saved details unchanged. To check again leave both fields empty, or enter both to replace them.

   Mark8ly stores both fields under AES-256-GCM in the shared database. Each encrypted value includes the tenant ID, store ID, provider and field name inside the authenticated envelope. The saved connection remains inactive. The development flag controls visibility and verification. Disabling it preserves existing encrypted rows. Do not put credentials in chat, logs, repository files or browser code.
4. Before enabling writes, verify authentication, the pickup address and a prepaid rate for known PIN codes. Compare the courier ID, INR cost and delivery estimate against the merchant portal. Confirm the account's billing and any actual postage separately.
5. Before live fulfilment, wire the tenant credential reader, persist the merchant reference, Shiprocket order and shipment IDs and AWB, and reconcile uncertain bookings before retrying. Use a separate reference per warehouse shipment. Confirm invoice taxes, discounts, package dimensions and billing address handling. The current pilot assumes domestic prepaid shipping with identical billing and shipping addresses.
6. Compare the shipment and label against the merchant dashboard. A pickup is a separate action. A cancellation acknowledgement is provisional until tracking confirms it. Live account acceptance, COD, returns, exports and push webhooks are outside this pilot.

## API contract

All paths below are relative to `https://apiv2.shiprocket.in/v1/external`.

| Operation | Endpoint | Checks |
| --- | --- | --- |
| Sign in | POST `/auth/login` | Dedicated API email and password. The bearer token is valid for ten days. Refresh early and retry a rejected read once. |
| Pickup verification | GET `/settings/company/pickup` | Match one verified Indian location by PIN, city and address. |
| Quote | GET `/courier/serviceability/` | Send pickup and delivery PINs, weight in kg and cod=0. Exclude blocked and international couriers. |
| Book | POST `/shipments/create/forward-shipment` | Re-quote the chosen service, require order creation and AWB assignment for the same courier. Never automatically replay writes. |
| Track | GET `/courier/track/awb/{awb}` | Match the AWB and read the carrier shipment ID and status. |
| Label | POST `/courier/generate/label` | Download a bounded PDF from the permitted HTTPS host without forwarding the bearer token. |
| Pickup | POST `/courier/generate/pickup` | Use the shipment ID and check the returned reference and schedule. |
| Cancel | POST `/orders/cancel/shipment/awbs` | Check status before and after submission. |

For future push updates, Shiprocket documents **Settings → API → Webhooks**, JSON POST, an optional `x-api-key` and HTTP 200 acknowledgement. Require a per-connection secret and confirm status through the authenticated tracking API. Avoid the reserved URL terms listed in the provider documentation. No webhook registration is needed for the current polling flow.
