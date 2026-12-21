# Dev go-live test plan (21 Dec 2026)

Run on dev (`*.dev.mark8ly.com`) with **new stores**. Stripe is in test mode: use
`4242 4242 4242 4242`, any future date, any CVC. Tick each line; note the store,
time and what you saw for anything that fails.

Countries a seller can pick today (sign-up and "add a store"), from
`packages/ui/src/shipping-countries.ts` and `supported_countries`:

| Country | Currency | Payments | Shipping | Tax |
|---|---|---|---|---|
| Australia | AUD | Stripe | Shippit, ShipStation | Flat 10% GST |
| New Zealand | NZD | Stripe | ShipStation | Flat 15% GST |
| United States | USD | Stripe | ShipStation | TaxJar |
| Canada | CAD | Stripe | ShipStation | Flat 5% |
| United Kingdom | GBP | Stripe | ShipStation | Flat 20% VAT |
| Ireland | EUR | Stripe | ShipStation | Flat 23% VAT |
| Germany, France, Italy, Spain, Netherlands | EUR | Stripe | ShipStation | Flat VAT |
| India | INR | Razorpay (seller's own keys) | Delhivery, Shiprocket | GST |

Rule (agreed 19 Dec): a country stays open only if its payment **and**
shipping pass below. Anything that fails is switched off before promotion.

## 0. Before you start

- [ ] Stripe test mode: Billing → Subscriptions and emails → Manage failed
      payments → cancel the subscription after the final retry.
- [ ] Use a different email (plus-addressing is fine) for each new store.

## 1. Stores to create

Six stores cover every integration. The EU countries share one setup, so one
EU store covers them; spot-check a second if time allows.

| # | Country | Why |
|---|---|---|
| S1 | Australia | Shippit + ShipStation, AUD billing, the main market |
| S2 | United States | TaxJar, USD |
| S3 | United Kingdom | GBP, VAT |
| S4 | Germany (or another EU) | EUR |
| S5 | New Zealand or Canada | the remaining currencies |
| S6 | India | Razorpay, Delhivery/Shiprocket, GST invoice |

## 2. Per store (repeat for S1–S6)

### Sign-up and onboarding
- [ ] mark8ly.com → Start: the country list shows only the 12 countries above
- [ ] Sign up with email: verification email arrives and the link works
- [ ] Onboarding: business name, country, currency (defaults to the country's), timezone
- [ ] Tax ID help text matches the country
- [ ] Store admin opens on `<store>-admin.dev.mark8ly.com`

### Sign-in
- [ ] Sign out, sign in with email and password
- [ ] Sign in with Google (S1 only)
- [ ] Set up a passkey, sign out, sign in with the passkey (S1 only)

### Store setup
- [ ] Branding: logo, colours, storefront preview
- [ ] Products: create one simple product and one with variants and images
- [ ] Product with personalisation (buyer upload), S1 only
- [ ] Inventory: stock levels, low-stock alert
- [ ] Pages: about, policies; the storefront shows them
- [ ] Custom domain screen opens (connect one only if you have a spare domain)

### Payments (customer checkout)
- [ ] S1–S5: Settings → Payments → connect Stripe (test). The onboarding link
      returns to admin and shows connected
- [ ] S6: Settings → Payments → paste Razorpay **test** keys and save
- [ ] Storefront: add to cart → checkout → pay
- [ ] Order shows as paid in admin; the customer gets the receipt email
- [ ] Tax line on the order matches the table above
- [ ] Invoice PDF downloads; the S6 invoice says "GST breakdown"
- [ ] Refund the order from admin; the gateway shows the refund (#1433)

### Shipping
- [ ] Warehouse / pickup address saved
- [ ] S1 Shippit: connect test mode, see carrier rates at checkout, book, print
      the label, status updates on the order
- [ ] S1–S5 ShipStation: connect, rates at checkout, create a label, cancel the label
- [ ] S6 Delhivery: create a shipment, tracking shows
- [ ] S6 Shiprocket: rates, create a shipment (note if rates look wrong)
- [ ] The order moves to fulfilled and the shipped email reaches the customer

### Billing (your plan with Mark8ly)
- [ ] Settings → Billing shows "Keep your store after your trial" in the
      store's currency, monthly and annual, trial end date about 90 days out
- [ ] Add card → Stripe Checkout in the store's currency → pay with 4242
- [ ] Back in admin: card on file, "You won't be charged until <trial end>"
- [ ] Cancel trial (on a different store from the one with a card): the end
      screen shows the date. Restore works and applies no discount
- [ ] Promo box: `SAVEOFFER20OFF3MONTHS` is refused
- [ ] S1 only, after Add card: cancel. The save offer (20% for 3 months)
      appears; accept it; the invoice preview shows the discount

### Help and support
- [ ] Help button (bottom right, desktop): Chat, Ticket, Setup and Help articles
      open the right pages; it is hidden on the POS screen and on the chat page
- [ ] Ask for help → Assisted setup request → upload images and a product CSV
- [ ] Console: the request appears, files download, "Send for review"
- [ ] Owner: approve, or request changes (max two rounds)
- [ ] Live chat with Tesserix support: send a message and a screenshot; the
      console sees both and replies
- [ ] Shopper → merchant support ticket from the storefront; the merchant replies
- [ ] Suggest a feature (Help button, or Tickets → Suggest a feature): the form
      has no priority; the ticket shows a "Feature request" badge; support
      replies and the merchant sees it. Slack posts only in production (or on
      dev with assisted-setup notices on); the message has no merchant email

### Marketing
- [ ] Coupon code and campaign: applied at checkout
- [ ] Gift card: buy, then redeem
- [ ] Loyalty points earned on an order
- [ ] Review left by a shopper; the merchant approves it
- [ ] Wishlist and "notify me when back in stock"

## 3. Once (not per store)

### Notifications and email
- [ ] New-order push on the merchant app
- [ ] Every email above arrived (verification, receipt, shipped, label,
      billing). Note any that went to spam

### In-store sales (S1)
- [ ] POS-lite sale; stock goes down; receipt

### Team
- [ ] Invite a staff user; they sign in; their role limits what they can do
- [ ] Audit log shows the actions

### Merchant app
- [ ] Android: Google sign-in, passkey, App Link from an email opens the app
- [ ] iOS TestFlight: sign in, orders, products, push
- [ ] Both: confirm an order and update stock from the app

### Developer surfaces
- [ ] API key: create, use once (CLI `mark8ly` or curl), revoke
- [ ] Outgoing webhook: create; an order event arrives; the failure retries

### Account lifecycle
- [ ] Close a store (use S5): the storefront goes offline and the admin is read-only
- [ ] Customer data erasure request completes

### Monitoring
- [ ] Sentry: anything that went wrong above shows in `mark8ly-web` or
      `mark8ly-api` with environment `development`

## 4. After the pass

- [ ] List any country whose payment or shipping failed, to switch off before promotion
- [ ] Tell me the failures; I'll fix them or turn the country off
- [ ] Then: production promotion, followed by the quick sanity check
