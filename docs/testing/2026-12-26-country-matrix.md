# Seller country matrix (26 Dec 2026)

Which countries a seller can open a store in, by payment, shipping and tax, and what dev testing has proven.
Sources: sign-up list `packages/ui/src/shipping-countries.ts`, `supported_countries` table (000090, 000161, 000205, 000206), carrier `SupportedCountries()`, go-live run log.

Every store can also use **Your own courier** (flat rates set by the seller). It is proven on every test store and works in any country.

## Open at sign-up today (12)

| Country | Payment | Shipping integrations | Tax at checkout | Dev result |
|---|---|---|---|---|
| 🇮🇳 India | Razorpay (seller's own keys) | Delhivery | India GST (HSN rates) | ✅ S6 signed off 24 Dec |
| 🇦🇺 Australia | Stripe Connect | Shippit, ShipStation | 10% GST, included in price | ✅ S1 signed off 25 Dec |
| 🇺🇸 United States | Stripe Connect | ShipStation (not rated: test account has AU couriers only; waived) | TaxJar, added on top | ✅ S2 signed off 25 Dec |
| 🇬🇧 United Kingdom | Stripe Connect | Easyship ✅, ShipStation (not tested) | 20% VAT, included | ✅ S3 sign-off after #1636/#1637 deploy |
| 🇨🇦 Canada | Stripe Connect | ShipStation (not tested) | 5% GST, added on top. **HST/PST provinces under-charged** | ✅ smoke 25 Dec (price, province, tax, Stripe country) |
| 🇳🇿 New Zealand | Stripe Connect | ShipStation (not tested) | 15% GST, included | ⏭ skipped (owner): same rules as AU |
| 🇩🇪 Germany | Stripe Connect | ShipStation (not tested) | 19% VAT, included | ⏭ skipped (owner): same rules as UK |
| 🇫🇷 France | Stripe Connect | ShipStation (not tested) | 20% VAT, included | ⏭ same rules as UK |
| 🇮🇹 Italy | Stripe Connect | ShipStation (not tested) | 22% VAT, included | ⏭ same rules as UK |
| 🇪🇸 Spain | Stripe Connect | ShipStation (not tested) | 21% VAT, included | ⏭ same rules as UK |
| 🇳🇱 Netherlands | Stripe Connect | ShipStation (not tested) | 21% VAT, included | ⏭ same rules as UK |
| 🇮🇪 Ireland | Stripe Connect | ShipStation (not tested) | 23% VAT, included | ⏭ same rules as UK |

Easyship is not limited to the UK: any store above can connect it, and rates come from the seller's own Easyship account.

## Planned for launch, not yet open (3)

Owner decision 24 Dec: open once Easyship passes on the UK store (it has).

| Country | Payment | Shipping | Tax | What is missing |
|---|---|---|---|---|
| 🇧🇪 Belgium | Stripe Connect | Easyship | 21% VAT, included | not on sign-up list; no `supported_countries` row |
| 🇭🇰 Hong Kong | Stripe Connect | Easyship | none | not on sign-up list; no `supported_countries` row |
| 🇸🇬 Singapore | Stripe Connect | Easyship (was Ninja Van) | 9% GST, included | not on sign-up list; row exists but inactive and set to Ninja Van |

Change needed: one migration (add BE, HK; reactivate SG with Easyship) plus three codes in `shipping-countries.ts`. Under the code freeze this needs the owner's OK.

## After launch, one batch (27)

Stripe countries where Easyship works only when the seller links their own courier account in Easyship: AT, BG, HR, CY, CZ, DK, EE, FI, GR, HU, LV, LT, LU, MT, NO, PL, PT, RO, SK, SI, SE, CH, JP, MY, MX, TH, AE. Open after one of them passes end to end on dev.

Rule (owner, 26 Dec): a country can open when Stripe or Razorpay supports sellers there AND at least one tested carrier (ShipStation, Easyship, Delhivery, Shippit) ships from it. Total possible: 12 open + 3 + 27 = 42.

Checked 26 Dec against stripe.com/global and Easyship's "Countries You Can Ship From" help article. Mark8ly uses Stripe direct charges on the seller's own account, so the seller's country only needs to be a Stripe country (no cross-border payout limit).

No match (left out): Brazil, Gibraltar, Liechtenstein (Stripe, but no tested carrier); Indonesia (Stripe preview only); Côte d'Ivoire, Ghana, Kenya, Nigeria, South Africa (Stripe extended network, no carrier); Albania, Bosnia, Iceland, Israel, South Korea, Serbia, Taiwan, Turkey, Ukraine, Philippines, Vietnam (Easyship, but no Stripe).

## Not opening

- ID, PH, VN: Stripe does not support sellers there.
- Ninja Van (SEA): never tested; switched off 8 Dec.
- Shiprocket (IN): hidden until its own dev test after launch.

## Open questions for the owner

1. Canada: open at launch with flat 5% (HST/PST provinces under-charged), or move to the post-launch batch?
2. BE, HK, SG: OK to merge the unlock change during the freeze?
3. ShipStation outside AU: rated only with AU couriers. Accept as proven (as for US), or test with a non-AU ShipStation account after launch?
