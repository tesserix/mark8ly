---
title: "Connect Easyship and test one order"
category: "Store Setup"
order: 5
---

Use a development store to check a shipping quote, a test payment and an unpaid Easyship shipment. You need store owner or admin access, an Easyship account and a test payment gateway. Keep the production token out of this test.

## New Demo Store live test

Only New Demo Store on development can switch modes. Other development stores use the sandbox. Production stores connect their own live accounts.

1. Create a separate Easyship API connection for this test. Grant rates and shipment read and write access only. Keep the sandbox token available in your secure account.
2. Check your real pickup location, item category, packed dimensions and weight. Open **Settings → Shipping → Easyship → Edit**. Select **Use live Easyship for New Demo Store**, paste the separate production token in the password field and save.
3. At checkout, choose a real Easyship quote with a test payment. Confirm the service, currency, fee and tax. Use only an approved recipient and address.
4. Send the paid test order once. Match its M8- reference in **Easyship → Shipments → To Ship**. Leave it unpaid. Do not buy postage or schedule a pickup.
5. To return to the sandbox, clear the live checkbox and re-enter the sandbox token. Export orders only in the mode used at checkout.

## Where can I ship from?

Easyship offers pre-negotiated services in Australia, Belgium, Canada, France, Germany, Hong Kong, the Netherlands, New Zealand, Singapore, the United Kingdom and the United States.

For these origins, link your own courier account in Easyship before creating labels.

- **Europe** — Albania, Austria, Bosnia and Herzegovina, Bulgaria, Croatia, Cyprus, Czech Republic, Denmark, Estonia, Finland, Greece, Hungary, Iceland, Ireland, Italy, Latvia, Lithuania, Luxembourg, Malta, Norway, Poland, Portugal, Romania, Serbia, Slovakia, Slovenia, Spain, Sweden, Switzerland and Ukraine.
- **Asia and the Middle East** — India, Indonesia, Israel, Japan, Malaysia, the Philippines, South Korea, Taiwan, Thailand, Turkey, the United Arab Emirates and Vietnam.
- **North America** — Mexico.

Check [Easyship’s current origin list](https://support.easyship.com/hc/en-us/articles/19262777924626-Countries-You-Can-Ship-From-With-Easyship). Origin support differs from delivery coverage. Shoppers see a service only when the courier can quote their address, parcel and currency. Your store and pickup warehouse must be in the same country.

## 1. Prepare the test store

1. Sign in to the development store as an **Owner** or **Admin**. Check the store name before opening [Settings → Shipping](/settings/shipping).
2. Under **Ships from**, select **Edit** on the pickup warehouse or **Add warehouse**. Enter a complete pickup address in the store country, including the region and postcode where applicable. Add a phone and contact email. Easyship requires both even if the warehouse form labels email optional.
3. Choose one physical product stocked at that warehouse. Check the variant weight in grams and packed dimensions in centimetres. Use a cart below the free shipping threshold so you can check the quoted price.
4. In [Payments](/settings/payments), confirm your payment gateway is in test mode. A sandbox shipping token does not put payments into test mode.

For live rates, each variant needs a positive price in the store currency and all three packed dimensions. Match the product's primary category slug to an Easyship item category, such as `home-decor`, `fashion` or `toys`. Mark8ly converts hyphens to underscores. In test mode only, missing dimensions use a 10 cm cube and unrecognised categories use `home_decor`. Check the actual packing and classification before going live.

## 2. Create an Easyship API connection

1. Sign in at [Easyship](https://app.easyship.com/). Confirm the company name. If you are new to Easyship, finish account setup and add your sender address.
2. Under **Integrations**, select [API & Webhooks](https://app.easyship.com/api-connections) and open **APIs**.
3. Choose **Create API Connection** for the first connection or **Add API Connection** for another store. If you already have a dedicated connection for this test store, open it instead.
4. Enter a unique **API Name**, such as “Development – My Store”, and select **Connect**.
5. On the connection page, scroll past **Production** to **Sandbox**. Both sections have their own access token and permissions. Only use the controls under **Sandbox** for this test.

## 3. Check sandbox permissions

Open **Standard Scopes** under **Sandbox**. Scroll inside the list to find both shipment permissions. Then check **Advanced API Endpoint Scopes** in the same section.

| Control | Permission | What Mark8ly uses it for |
| --- | --- | --- |
| Read shipment information | `public.shipment:read` | Check for an existing shipment before export |
| Create and modify shipments | `public.shipment:write` | Create an unpaid shipment |
| Rates | `public.rate:read` | Check the connection and get courier quotes |

Use only the permissions needed for this connection. The test does not require label purchase, pickup, payment or webhook access. Easyship sandbox calls are free and return sample data. See [sandbox limitations](https://developers.easyship.com/docs/sandbox).

Under **Sandbox → Access Token**, copy the token for this connection. The sandbox prefix is `sand_`. Never use the example from the developer documentation. Paste the token only in your store's Easyship token field. Keep it out of support messages and screenshots.

## 4. Connect the warehouse in Mark8ly

1. Open **Settings → Shipping → Easyship**. You can keep your own delivery prices and offer Easyship alongside them. To change an existing connection, select **Edit**.
2. Confirm **Test mode** and paste the sandbox token into **Easyship sandbox token**. Production uses a separate **Easyship production token** in **Live mode**.
3. Check the pickup warehouse, handling fee, free shipping threshold and default parcel weight.
4. **Active** is selected for new connections. Choose **Connect Easyship**. Mark8ly checks a sample rate before saving. The store needs its own verified connection before shoppers see rates.
5. Refresh and check for **Active** and **Test mode**. To pause quoting later, select **Edit**, clear **Active** and choose **Save configuration**. Leave the token blank to keep the saved credential.

## 5. Check one shopper order

1. Open the development storefront. Add one unit of the selected variant and go to checkout. Use a test inbox you control, a test delivery address and a phone number.
2. Wait for rates to finish loading. Select a service marked **Sandbox** and **via Easyship**. A manual option or another carrier will not test Easyship export.
3. Check the service, currency, delivery amount, tax and total. The delivery amount includes any handling fee unless free shipping applies. Import duties can apply separately.
4. Use the gateway's sandbox payment method once. Stop if the payment page is live. Save the Mark8ly order number from the confirmation page.
5. Open **Orders → All Orders**. Match the item, quantity and amounts. Confirm the order is **Paid**, **Confirmed** and unfulfilled. If payment is pending, check the payment webhook before attempting another charge.

## 6. Export and verify the shipment

Owners and admins can check paid Easyship orders while the store connection is active. Only send a confirmed, paid order that has no shipment. Choose **Check Easyship status** to refresh the shipment ID, label and pickup information without sending the order again. Sandbox shipments can be checked here even if the regular Easyship dashboard is empty.

Open the customer order page to compare the delivery update. Both pages check Easyship about once a minute while visible. Customers see a delivery summary. A generated label means the parcel is awaiting collection. Record dispatch and tracking separately in Mark8ly. These checks do not change payment, fulfillment, refunds or send emails.


1. On that order, select **Send paid order to Easyship** once. This shares the order items and delivery details with Easyship. It does not buy postage, schedule pickup or mark the order shipped.
2. Check for a shipment ID and the reference that starts with `M8-`. The reference uses the internal order ID. Copy the shipment ID before leaving the page. The order reference stays visible after reload so you can look up the shipment without sending it again.
3. If the sandbox exposes a matching record, compare the reference, courier, destination, contents and weight. Sample responses can differ from live shipments. A response alone cannot establish that the shipment is visible in the production dashboard.
4. Stop before buying postage. For a separate tracking rehearsal, use a test courier and fictional tracking number only on a test order. Recording dispatch can update fulfillment and send email.

### Why the dashboard can be empty

A [sandbox](https://developers.easyship.com/docs/sandbox) export can succeed while the regular Easyship dashboard shows no shipments. Avoid sending the order again to make it appear. Ask your developer to look up the shipment by its `M8-` reference with the sandbox connection. Compare the destination, courier, weight, merchandise value and delivery charge with Mark8ly.

Mark8ly exports a draft. If you test label generation separately in the sandbox, the packing slip can show your test order while the label shows a different example courier and address. Never ship with a sample label. The packing slip shows merchandise value. Check shipping and tax in the Mark8ly order total.

## When a step fails

- **No Easyship card** — Check the store, owner or admin access and whether connected couriers are enabled for the deployment.
- **Could not verify Easyship** — Check that the token comes from this connection's Sandbox section, Rates is enabled and the selected warehouse has a complete address, phone and email.
- **No matching quote** — Try a domestic address first. Check stock at one warehouse, product weight, box size, currency and courier availability. Split warehouse orders need another delivery method.
- **Export button missing** — Confirm the shopper chose Easyship and that the paid order has no shipment. Open it as the owner.
- **Export unconfirmed** — Check both shipment permissions. Look up the reference before retrying. If you cannot confirm the result, give support the order number, reference, time and redacted error. Do not place another order to retry an export.

## Before taking live orders

The sandbox cannot verify live courier coverage, prices, billing or physical delivery. Review your Easyship subscription, rate allowance and courier agreements. Check each intended origin and destination, the real pickup address, package, customs values, country of manufacture and tariff codes. A country appearing in checkout does not guarantee a service.

Use a separate production setup when you are ready to go live. Review and buy postage in Easyship. After dispatch, record the courier and tracking number in Mark8ly. Manage cancellations and label refunds in Easyship. Tracking entry is manual.
