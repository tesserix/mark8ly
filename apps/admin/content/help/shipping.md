---
title: "Configuring Shipping"
category: "Store Setup"
order: 4
---

Use **Settings → Shipping** to choose where you deliver, what shoppers pay and how you book a courier. This guide also covers a test purchase, ShipStation export and delivery checks.

## Connect Easyship

1. As store owner, choose carrier rates in **Settings → Shipping**. Add a pickup warehouse in your store country with a phone number and email. Check product weights and packed dimensions.
2. In [Easyship APIs & Webhooks](https://app.easyship.com/api-connections), create a separate API connection for the store. Enable advanced rates (`public.rate:read`), shipment lookup (`public.shipment:read`) and shipment creation (`public.shipment:write`). Check your plan and API allowance first.
3. Open **Easyship**, select the warehouse and paste the matching token. Development uses sandbox examples. Production uses live quotes. Saving checks rate access with a sample parcel. Leave the key blank on later edits to keep it.
4. Enable **Active** when ready to offer domestic and international delivery. Test the destinations you plan to serve. Couriers, addresses, parcel details and account eligibility determine which services appear. Prices use the store currency. Import duties can be payable separately. Split warehouse orders need another delivery method.
5. For a confirmed, paid Easyship order, choose **Send paid order to Easyship**. This creates an unpaid shipment. If the result is uncertain, search Easyship for the displayed reference before retrying. Review the selected courier, package, customs values, origin and tariff codes in Easyship. Buy the label there and arrange handover.
6. After dispatch, record the courier and tracking number on the Mark8ly order. Manage cancellations and label refunds in Easyship. Tracking updates are manual.

## Shipping zones

A zone is a group of countries or regions that share the same shipping options. A typical setup is:

- **Domestic** — your home country.
- **International** — everywhere else, or split into specific regions (EU, North America, Asia-Pacific) if you want different rates.

Each zone holds one or more rates. You can name rates anything that makes sense to your customers — `Standard Shipping`, `Express Delivery`, `Economy International`, and so on.

## Rate types

Mark8ly supports three rate structures, and you can mix them within a single zone.

| Type | When to use |
| --- | --- |
| **Flat rate** | Simplest setup — one fixed amount regardless of cart contents. |
| **Weight-based** | Charge based on the total weight of items in the cart, using tiers you define. |
| **Free shipping** | Always free, or unlocked when the cart hits a threshold (e.g. orders over $50). |

A common combination: **free shipping over $50** plus a **flat rate for smaller orders**, both in the same domestic zone.

## Product weights

Enter packed weights in grams and check parcel dimensions before quoting. Check the carrier's default parcel weight for products with no saved weight. A missing or incorrect weight can change the price and available services.

## Choose how to charge for delivery

With **manual delivery**, you set the customer price. You can buy postage separately. With **live rates**, a connected carrier quotes for the parcel and destination. Customers choose a delivery option such as Express. Your team is responsible for choosing a service that meets the promise.

In **Settings → Shipping**, check the pickup warehouse, currency, delivery options, handling fee and free shipping threshold. For ShipEngine, open **Edit → Check ShipStation account**. Confirm the ship-from address matches a real pickup and return location and that a carrier can quote. Only then select **Active** and save. Keep sample addresses out of live warehouse settings.

## Validate a test order

1. Use a test store, a test payment gateway and an inbox you control. Check the shipping connection separately. Stripe sandbox payments can still export to a live ShipStation account.
2. As a shopper, add one physical item below the free shipping threshold. Enter a supported address and phone number. Choose delivery and wait for tax and total to finish updating. Record the option, promised window and amounts before paying once.
3. Open the confirmation page and **Orders → All Orders** in admin. Match the order number, payment status, quantity, item price, delivery option, shipping, tax and total. Check the customer's inbox and the store's new-order notifications separately.
4. For a paid manual order, search ShipStation's **Awaiting Shipment** by order number first. If absent and you intend to create a ShipStation record, use **Send paid order to ShipStation** when available. This shares the order and recipient details. It does not buy postage. If the result is unclear, search again before retrying.
5. Confirm there is one matching order. Compare the SKU, quantity, destination, weight and **Total Paid**. Check **Requested** too. If it says **Not Specified**, use the delivery promise recorded in Mark8ly when selecting the service.

For example, a mug priced at A$24.00 plus A$14.95 express delivery costs A$38.95 before tax. With A$3.90 tax, the shopper pays **A$42.85**. ShipStation may show A$38.95 under **Total** and A$42.85 under **Total Paid**. The A$14.95 is the shipping charge collected from the shopper. Compare the actual postage separately in **Cost Review**.

## Validate fulfillment and tracking

1. In **Browse Rates**, check the origin, destination, packed weight, package and dimensions. For a 1–2 business day promise, use the lowest-cost service that meets the window, allowing for pickup cutoffs. If none qualifies, review the promise with the customer before shipping.
2. Stop before purchasing a live label unless you intend to pay and ship. Use simulation for a practice run where available. For a real shipment, buy the label once and arrange pickup or drop-off. A label alone does not mean the courier collected the parcel.
3. For manual delivery or postage bought outside Mark8ly, check whether tracking is present in Mark8ly. If missing, use **Mark as shipped** at dispatch and record the courier and tracking number. Update manual delivery after confirming receipt. Exporting an order alone does not enable tracking updates.
4. For a connected shipment with tracking enabled, compare courier scans with the admin timeline and the customer's order page. Check the dispatch email links to the right parcel. At delivery, check the receipt, the merchant notification and the order's fulfillment status separately. For split orders, check every parcel.
5. If a scan is missing, refresh tracking where available. A first scan of **Delivered** can skip the in-transit email. If the shipment says **Delivered** but the order still says **Unfulfilled**, check warehouse allocations and any remaining items. Contact support before creating another shipment.

## When ShipStation blocks rates

If **Rate Browser** requests wallet activation, complete setup in ShipStation with the account owner. If verification returns **403**, stop repeated attempts. Sign in through a fresh browser session, open **Settings → Shipping → Carriers** and retry once. If it persists, contact ShipStation support with the time, time zone, step and redacted error. Never share a password, MFA code, API key or card details.

See [ShipStation carrier activation](https://docs.shipstation.com/using-shipstation-carriers) and [sandbox eligibility](https://docs.shipstation.com/sandbox). A ShipStation web account does not automatically include an API sandbox.

## International shipping

Selling internationally adds customs, duties, and longer delivery times to the equation.

- Communicate expected delivery windows on your storefront and in confirmation emails.
- Decide upfront whether to offer **delivered-duty-paid** pricing or let customers handle import charges.
- Document your policy clearly on a `Shipping` page.

> Mark8ly doesn't currently calculate duties and taxes for international shipments. Factor these costs into your pricing strategy or document them on your shipping policy page.
