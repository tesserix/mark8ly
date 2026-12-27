# Go-live test run (dev) — live checklist

Updated by Claude as we go. Legend: ✅ pass · ❌ fail (see Findings) · ⏭ skipped/n.a. · blank = not run.
Who: **You** = owner (accounts, passwords, OTPs, keys, card entry, placing orders).
**Claude** = drives the admin and storefront in your browser session, watches logs/Sentry, fixes.

## Stores

| # | Country | Payments | Shipping | Owner email tag | Store slug | Status |
|---|---|---|---|---|---|---|
| S6 | India | Razorpay test | Delhivery (live API) | `+in-owner` | `india-store` | ✅ signed off 24 Dec (posted to #mark8ly-supports) |
| S4 | Germany (EU) | Stripe Connect test | ShipStation | `+de-owner` | — | ⏭ skipped (owner 25 Dec): Stripe proven on S1/S2/S3, ShipStation on S1; shared ShipStation account has AU couriers only; VAT-inclusive rules same as UK |
| S5 | New Zealand / Canada | Stripe Connect test | ShipStation | `+nz-owner` | `canada-store` | ⏭ NZ skipped (owner 25 Dec): GST-inclusive like AU. Canada: ✅ smoke passed 26 Dec; flat 5% accepted for launch (owner) |
| S1 | Australia | Stripe Connect test | Shippit staging, ShipStation | `+au-owner` | `aus-store` | ✅ signed off 25 Dec (posted to #mark8ly-supports) |
| S2 | United States | Stripe Connect test | ShipStation, TaxJar | `+us-owner` | `us-store` | ✅ signed off 25 Dec (posted to #mark8ly-supports) |
| S3 | United Kingdom | Stripe Connect test | Easyship sandbox, ShipStation | `+uk-owner` | `uk-store` | ✅ signed off 26 Dec (posted to #mark8ly-supports) |

## Per-store flow

1. **You:** sign up the store, verify email, onboarding.
2. **You:** paste payment and shipping keys (Stripe: connect + "Skip this form").
3. **Claude:** admin walkthrough (section A).
4. **You:** create a storefront customer (`+xx-buyer`), sign in, place the order and pay.
5. **Claude:** order lifecycle (section B), then storefront interactions (section C).

## A. Admin (Claude)

| Check | S6 | S4 | S5 | S1 | S2 | S3 |
|---|---|---|---|---|---|---|
| Sign-up: country list = 12 countries; currency/timezone default (You) | ✅ | | | ✅ aus-store signed up by owner (A$, Australia/Sydney) | ✅ us-store signed up by owner (USD, America/New_York) | |
| Dashboard loads, no console errors | ✅ | | | ✅ | ✅ | |
| Payments connected (shows connected / test mode) | ✅ | | | ✅ Stripe Active · Test mode | ✅ Stripe connected (owner) | |
| Shipping connected; warehouse/pickup address saved | ✅ | | | ✅ Shippit (Kings Park, tracking on) + ShipStation Live (3 carriers) | ✅ warehouse New York (350 5th Avenue, NY 10118); ShipStation saved with "add warehouse" unticked (F185, F186) | |
| Branding: logo, colours, storefront preview | ✅ page loads (Support email "Not set", see F45) | | | ✅ tagline saved, shows in footer (~5 min, F180) | ✅ test logo uploaded + tagline "Small-batch goods from New York"; both live on storefront after a few minutes. Logo preview shows a broken image right after upload, fine after reload (F194) | |
| Product: simple, with weight/dimensions | ✅ | | | ✅ candle A$34.95 0.45 kg | ✅ Soy Candle $24.95, stock 20, 0.45 kg 8×8×10 cm; units kg/cm on a US store (F187) | |
| Product: variants + images | ✅ | | | ✅ tea towel 3 colours, 2 images (F150–F152) | ✅ Canvas Tote Bag 3 colours ×5, 2 images; weight entered with the first option save dropped to 0 kg (F188), fixed via Set all weights | |
| Product: personalisation (S1 only) | ⏭ | ⏭ | ⏭ | ✅ short text, 20 chars (F151) | ⏭ | ⏭ |
| Inventory: stock levels, low-stock alert | ✅ | | | ✅ per-warehouse stock (Sydney 19); low-stock alert not checked | ✅ dashboard Low stock alerts lists all 3 tote colours (5 left, threshold 10) | |
| Categories / collections | ✅ | | | ✅ Candles, Kitchen | ✅ Candles (created from the product form) | |
| Pages: about, policies; visible on storefront | ✅ page loads, no pages yet | | | ✅ return policy live + footer link | ✅ About page published, live at /pages/about | |
| Tax settings match country | ✅ | | | ✅ GST included (F153 fixed) | ✅ TaxJar sandbox saved: Active · Test mode (after #1627); first try failed (F184) | |
| Marketing: coupon + campaign created | ✅ | | | ✅ AUTEST10; campaign draft, link dialog ok, send blocked until support email | ✅ USTEST10 10% active; campaigns page opens (campaign not created yet) | |
| Marketing: gift card product | ✅ | | | ✅ A$25 to +au-buyer (F154) | ✅ $25 card issued to +us-buyer (active, 3:23 am EST = store time); redeem on order 2 | |
| Loyalty settings | ✅ | | | ✅ defaults on | ✅ set up with defaults: 1 pt/$1, $0.01/pt, min 100, 365 days | |
| Custom domain screen opens | ✅ | | | ✅ | ✅ | |
| Team: invite staff (You accept with `+xx-staff`), role limits | ✅ accept (F21 fixed); staff: no Billing, Team read-only, New product "No access" | | | | ⏭ S2 has no staff tag (done on S6) | |
| Audit log shows actions | ✅ (F34) | | | ⏳ orders, refund, ticket, fulfil logged; loyalty + warehouse add via #1590; default/reorder/stock via #1610 | ✅ warehouse, Stripe (warning), products, coupon, loyalty all logged with owner email | |
| API key: create, use once, revoke | ⏭ no admin page; via CLI (`mark8ly login`) | | | | ⏭ no admin page; CLI check in section D | |
| Outgoing webhook: create, event arrives | ✅ (404 from test URL, retries shown) | | | ✅ order.placed sent; 405 from example.com logged, Replay offered | ✅ order.placed sent on order 1 (example.com answers 405, as expected; retry pending) | |
| Billing page: trial, currency, monthly/annual | ✅ ₹9,599/yr (save ₹2,389), trial to 21 Mar 2027 | | | ✅ ends 24 Mar 2027, A$ | ✅ trial ends 25 March 2027; annual $182.00 (save $46.00) | |
| Billing: add card (You), "won't be charged until" | | | | | ⏭ owner 25 Dec: same code as S1/S6, already signed off there | |
| Billing: cancel trial / restore; `SAVEOFFER20OFF3MONTHS` refused | ✅ SAVEOFFER20OFF3MONTHS and a made-up code both refused with a clear message (cancel/restore: Y) | | | ✅ code refused; cancel → ends 24 Mar 2027 → restored; no save offer (annual plan, by design) | ✅ code refused with a clear message (cancel/restore not repeated) | |
| Help button: Ticket, Suggest a feature, Help articles; no Live chat | ✅ | | | ✅ | ✅ ticket, feature, setup help, articles; no live chat | |
| Support ticket + feature request created | ✅ ticket TKT-00002 created; feature request form opens (held: posts to team Slack — owner OK) | | | ✅ TKT-00001 (dev console shows prod only); feature request skipped | ✅ TKT-00001 ticket + TKT-00002 feature request | |
| Assisted setup request (one store) | page + both workbook downloads OK (200, ~85 KB); submit held — needs the consent box ticked (owner) | | | page + workbook downloads load; send not repeated (same code as S6) | ⏭ done on S6/S1 (same code) | |
| Version `v2026.12.22` under Sign out → What's new | ✅ | | | ✅ | ✅ | |
| Navigation search finds pages | ✅ shipping/invoice/coupon/staff; ⚠️ "gst" finds nothing (F49) | | | ✅ tax/shipping; "gst" none (F49) | ✅ tax → Tax ID, Payments; shipping → Shipping, Warehouses, Carriers; "sales tax" none (like F49) | |
| Settings: every page opens without error | ✅ 37 pages | | | ✅ 14 pages | ✅ 16 settings + 5 marketing pages (warehouses → shipping, assisted-setup → support, by design) | |

## B. Order lifecycle (You place it, Claude validates)

| Check | S6 | S4 | S5 | S1 | S2 | S3 |
|---|---|---|---|---|---|---|
| Shipping rates shown at checkout (You) | ✅ Delhivery ₹56.78 (F35) | | | ✅ ShipStation + Shippit rates; grouped by speed in #1608 | ✅ flat-rate Standard $6.95 (3–5 days) at checkout; ShipStation waived (F192) | |
| Payment succeeds (You) | ✅ UPI test, M-IND-261221-00051 | | | ✅ Stripe test | ✅ order 1 M-USS-261225-00001 paid by owner (Stripe test) | |
| Order appears in admin as paid | | | | ✅ M-AUS-261224-00001 | ✅ Confirmed · Paid · $30.90 (24.95 + 6.95 − $1 loyalty) | |
| Tax line correct | ✅ new checkout: 18% default = ₹323.64 on ₹1,798 (shipping untaxed); order 00051 predates it | | | ✅ Includes GST A$3.79 of A$41.67 | ✅ order 2 M-USS-261225-00002: $3.17 = 8.875% of ($32 − $3.20 coupon + $6.95 shipping); TaxJar sandbox, after #1631/#1632/#1633 | |
| Receipt email to buyer (You confirm inbox) | ⚠️ F37, F38 | | | ✅ invoices 00001–00003, receipt 00001; receipts 00002/00003 lost (F177, #1613) → 00002 re-sent and arrived 25 Dec | ✅ "Invoice for order M-USS-261225-00001" to +us-buyer with INV-USS-261225-00001.pdf attached (checked in Gmail) | |
| New-order notification to merchant | | | | ✅ order 5 and 8 (8: A$39.62 total, sender "aus store", F173) | ✅ "New order M-USS-261225-00001 on us store" ($30.90, admin link) to +us-owner | |
| Invoice PDF (S6: GST breakdown) | ⚠️ blank in email (F38); download OK | | | ✅ emailed + download; showed $ (fixed #1601) | ✅ INV-USS-261225-00001 downloads (PDF, 200) | |
| Stock decremented | | | | ✅ candle Sydney 19→18 | ✅ Soy Candle 20 → 19 | |
| Create shipment / label | ✅ AWB 47763810000173 (auto-booked a pickup, F48) | | | ✅ ShipStation live (order 1); ✅ Shippit: orders 4+5 on retry, order 8 first try after #1614 | ✅ own courier: marked shipped, USPS + tracking (labels n/a, ShipStation waived) | |
| Label downloads | ✅ 200 application/pdf 53 KB, shipping-label-47763810000195.pdf | | | ✅ | ⏭ n/a (no ShipStation label, F192 waived) | |
| Tracking / status updates | ✅ Refresh tracking → "Tracking synced", pending (minor: Service line disappears after refresh) | | | ✅ orders 1–3 Australia Post TESTAU0001–3 → Delivered; buyer tracking page shows it | ✅ buyer order page: USPS, tracking number, In transit, working USPS tracking link | |
| Cancel label (ShipStation) / cancel shipment (Delhivery, no pickup) | ⚠️ cancelled at Delhivery; app said failed (F47) | | | ✅ voided, in ShipStation Voided list | ⏭ n/a (F192 waived) | |
| Fulfilled + shipped email | | | | ✅ orders 1–3 and 8 (sent on in-transit, not at label creation, by design) | ✅ "Your order M-USS-261225-00001 has shipped" with tracking | |
| Return requested (buyer) → approved | | | | ✅ R-AUS-261224-00001 requested → approved → received (F178 copy, #1617); R-AUS-261225-00002 on order 4 (after #1617/#1619): approved → received → A$1 refund → email ✅ | ✅ R-USS-261225-00001 ("Changed my mind") from +us-buyer account → approved with pickup note → marked received; refund suggests $23.95 (item less $1 loyalty, shipping excluded) | |
| Refund from admin; gateway shows refund | | | | ✅ A$10.00 partial on 00001 (owner-approved): admin "Refunded −A$10.00", API 200, buyer email "Partial refund issued… A$10.00"; Stripe side not checked: the Stripe connector sees only the platform account, not the store's own standard account (check in the store's Stripe dashboard); return refund A$34.95 on 00003 (owner amount) → order shows −A$34.95, no buyer email (F181, #1619) | ✅ $23.95 (owner chose suggested) on R-USS-261225-00001 → order "Partially refunded"; buyer got "Partial refund issued" email. Stripe dashboard not checked | |
| Coupon applied on a second order | | | | ✅ AUTEST10 −A$5.90 (rounding F163) | ✅ USTEST10 −$3.20 (10%), coupon shows 1 use | |
| Gift card bought and redeemed | | | | ✅ A$25 used in full on order 2 | ✅ $25 redeemed in full on order 2 (card Depleted, REDEEM −$25.00); order paid $13.92 by Stripe | |
| Loyalty points earned | ✅ buyer has 999 points after order 00051 (offered at checkout, worth ₹9.99) | | | ✅ 100 pts redeemed −A$1.00; 120 pts earned on delivered orders | ✅ 100 pts redeemed (−$1) on order 1; buyer now has 23 pts after order 1 delivered | |

## C. Storefront (Claude, in the buyer's session)

| Check | S6 | S4 | S5 | S1 | S2 | S3 |
|---|---|---|---|---|---|---|
| Home, product, category, search pages | ✅ | | | ✅ search box ok; About page link 404 (F161) | ✅ home, shop (2 products, Candles filter), tote page with 2 images + 3 colours | |
| Currency and prices correct | ✅ | | | ✅ A$ | ✅ after #1629 (0205cae): $24.95 / $32.00 everywhere on storefront | |
| Cart: add, update qty, remove | ✅ S qty 3 → capped to 2 with notice; line "Block Print Kurta – S" (F29 fixed, #1498) | | | ✅ | ✅ qty 1→2 ($49.90), remove → empty cart | |
| Account: profile, addresses, order history | ✅ | | | ✅ orders, gift cards, loyalty, tickets pages | ⏭ owner 25 Dec: same code as S1/S6, already signed off there | |
| Order detail + tracking page | ✅ | | | ✅ order 1 now Australia Post, Delivered (F166 edge case open, small) | ✅ thank-you page + order page with timeline and tracking | |
| Wishlist | ⏭ not built | | | N/A (app-only, out of launch scope) | ⏭ app-only, out of launch scope | |
| Notify me when back in stock | ⏭ not built | | | ✅ Charcoal 0 → subscribed → restocked → email arrived | ⏭ owner 25 Dec: same code as S1/S6, already signed off there | |
| Review submitted → merchant approves → shows | ✅ | | | ✅ pending → approved → shows; name showed email prefix (F176, #1612, fixed for new reviews) | ⏭ owner 25 Dec: same code as S1/S6, already signed off there | |
| Contact / support ticket → merchant replies | ✅ | | | ✅ TKT-00002 reply → resolved → buyer email | ⏭ owner 25 Dec: same code as S1/S6, already signed off there | |
| Policy pages, footer links | ✅ | | | ✅ Returns + privacy | ✅ footer: About us (/pages/about 200), Returns (/policies/returns 200, saved text), Shopper privacy | |
| Mobile width layout | ⏭ owner (phone) | | | ✅ 390px, no overflow | ⏭ owner 25 Dec: same code as S1/S6, already signed off there | |

## D. Once only

| Check | Result |
|---|---|
| Merchant app (dev-apk / TestFlight): sign in, orders, products, push | |
| Android App Link from email opens the app | |
| POS-lite sale (S1) | ✅ M-AUS-261224-00006, Sage tea towel cash A$24.00, change A$26.00 |
| Close a store (S5): storefront offline, admin read-only | |
| Customer data erasure request | |
| Sentry: errors from the run visible, env `development` | |
| CLI `mark8ly` against dev with an API key | |

## E. Full feature coverage (S6 first, every app screen)

Added 22 Dec at the owner's request: everything in the apps gets exercised, not only the core flow.
Owner: C = Claude solo, Y = needs you (payment, password, device).

| Area | Check | Who | S6 |
|---|---|---|---|
| Customers | List, search, detail (orders, addresses, loyalty, notes), export | C | ✅ list, search, tag filter, tags, notes (persist), block/unblock; ⚠️ F60, F61, F62 |
| Reviews | Admin list, detail, approve/hide/reply; storefront shows reply | C | ✅ guest review → pending; title kept separate; reply; approve shows on storefront with reply; helpful counts once, persists, shows in admin; reject hides; feature toggle. Minor: reply author "Store Owner" in admin vs "Store Team" on storefront |
| Segments | Create rule-based segment, member count, edit | C | ✅ create "Has placed an order"; count 0 → 1 after buyer opted in (opt-in only, F63) |
| Campaigns | Create email campaign to a test-only segment, preview, send, email arrives, unsubscribe link works | C + Y (inbox) | ✅ after #1514: resumed → email arrived; unsubscribe link + confirm → unsubscribed, re-opted in; email fonts/formatting fixed (F83, F84 #1523, re-tested). Builder gaps F66 |
| Coupons | % and fixed, min order, usage limit, expiry, one per customer; refused cases show a clear message | C | ✅ fixed ₹100 + min ₹1,000 + limit 5 created; below min refused; above min −₹100 with tax split 18%/5%; one code at a time. ⚠️ message wording F67 |
| Gift cards | Admin issue + disable; storefront buy (Y pays), balance page, redeem, partial use, account Gift cards page | C + Y | ✅ issue ₹200 (negative refused), email arrives with code, balance page (lowercase/spaces ok, bad code refused), account page lists both cards, applies after tax at checkout. ❌ expiry F69, no disable F70. Buy + redeem on paid order: Y |
| Loyalty | Settings, earn on order, redeem at checkout, member detail, account Loyalty page | C + Y | ✅ settings, members, earn 899 + signup 100 = 999, member history, account page + referral link; ⚠️ F71 |
| Referral | /join and /r/[token] link, reward | C + Y | ✅ owner signed up a new buyer via the test buyer's ?ref= link → new customer in admin; Referrals tab shows referrer → referee "Completed" 23/12; new buyer card shows own code + 100 signup points. Bonuses 0/0 by config (F119); empty tier pill (F118 #1537) |
| Personalisation | Product with personalisation fields (text + upload/crop), cart and checkout carry it, admin downloads it | C + Y | ✅ saree: optional short-text "Name for the gift tag" (20 chars) added; storefront caps at 20; cart + checkout show "Asha". Minor: label placeholder stays "Upload your photo" after switching type. Pending Y: paid order → admin shows it; image upload/crop |
| Wishlist | Mobile storefront app only (no web UI); API exists | Y (app) | n/a — app-only; storefront app out of launch scope (owner, 22 Dec) |
| Back-in-stock (notify me) | API exists; no UI on web or app found, see F59 | C | |
| Returns & replacements | Buyer requests return and replacement; admin approve/reject, return label, received, refund or replacement order; buyer emails | C + Y | 🔄 order 00201 (kurta S, Standard delivery) shipped TEST00201 → delivered → buyer requested return (R-R-IND-…, F109/F110) → empty reject reason refused ✅ → rejected with reason → buyer sees "Return request declined · Reason…" and can request again ✅ (F111, F112). 2nd request R-R-IND-…-00101 approved with pickup notes ✅ → buyer sees "Return approved" + notes + slip ✅. Blocked: no Mark received/refund in admin (F114 #1536); F115, F116. Earlier: a return needs any shipment on the order (not delivery). Code checked: approve = status + free-text pickup note (no carrier call, outbox → merchant webhooks only); replacement = request type + note (no auto order). No-Delhivery route: enable an Own delivery option (Settings → Shipping), owner places one order choosing it, Claude marks shipped → buyer requests return → reject/approve/receive; refund step = owner (Razorpay test refund). Otherwise needs a live Delhivery label kept open. Admin page loads, buckets empty |
| Settings (every page, functionally) | Each settings page: change a value, save, reload, value kept; invalid input shows a clear error | C | ✅ stores (name round-trip, storefront updates), payments (Razorpay test connection), tax-id (bad GSTIN refused), domains (spaces + unregistered refused), notifications (round-trip), branding (tagline, bad email refused; F72), pages (F73), billing promo; audit F74/F75. Account/security/MFA/passkeys + testimonial: Y |
| Support (every page) | Tickets new/reply/close, chat, help articles + search, videos, platform tickets, assisted setup, What's new | C | ✅ customer ticket reply + resolve; merchant ticket TKT-00002 created (reaches platform console); help articles + search (F77); chat → tickets (by design); /support/platform 404 (unlinked). F79 |
| Products | Import CSV + job page, categories, bulk edit, archive | C | ✅ bulk unpublish → Draft → product 404 → publish back; import 3 rows → 2 drafts + 1 error with clear error CSV; bulk archive; category feature toggle; kurta sizes S=2/M=0/L=0 → storefront M, L "Out of stock" disabled, S selectable ✅ (no compare-at price field in editor). ⚠️ F80 |
| Pages | Create About + policy page, shows on storefront and footer | C | ✅ About page created, published, live at /pages/about (footer link: not yet) |
| Settings | General, tax, tax ID (GSTIN), warehouses, themes, testimonial, notifications, SSO, attestation, webhooks | C | ✅ general → stores (done); tax page (info only, F92 copy); warehouses: state required ✅, bad PIN/phone saved (F85 #1524), list lag (F86), no default (F87); webhooks: deliveries list ✅, localhost refused but form hung (F88 #1525), disabled-webhook events shown failed (F89); attestation US/CA only, not signed (F92); branding Theme palette round-trip → storefront accent updates immediately ✅ reverted; SEO JSON-LD XSS (F90 #1526), can't clear fields (F91 #1527); Policies return policy edit → /policies/returns updates (stale-while-revalidate, 2nd load) ✅ reverted; Watermark on → /media/p/ images watermarked bottom-right ✅ → off. Footer: Instagram "not a url" refused ("Invalid URL scheme", field not highlighted), valid URL → footer link ✅, clearing → F91. Homepage: announcement on → storefront strip above promo bar ✅, off → gone within ~1 min ✅ (switch has no accessible name — F92). Not yet: Advanced (custom CSS, after #1527), homepage sections/hero. Testimonial, SSO, account security: Y |
| In-store / POS | /sell sale, cash/UPI, stock moves, receipt | C + Y | ✅ enable in settings; sale of saree, cash ₹1,600 → change ₹26.04; order M-IND-261222-00101 (time in store tz); tax ₹74.96 = CGST 37.48 + SGST 37.48 (correct split rounding); stock 9→8; recorded refund + restock → 9. ⚠️ F81 |
| Support | Chat, help articles + videos, platform tickets, assisted setup | C | |
| Dashboard + analytics | Hero, setup checklist, analytics tabs, orders list search/filters | C | ✅ checklist 8/10 correct; revenue gross ₹2,530 / net ₹956 correct; F94 (#1530), F95 (decision), F96 reviews tab (#1531); orders search "Test Buyer" → 2; storefront search partial/case/multi-word/no-match ✅; admin bell F98 (#1532), F99; status=cancelled → 00001; channel=in_store → 00101; payment=refunded → 00101 ✅; no export (F97) |
| Paid order 00151 (owner) | Personalised saree + own delivery + gift card + loyalty redeem | Y + C | ✅ "Asha" on admin order; tax 5% on discounted ₹1,489 = ₹74.45; gift card ₹50 → ₹0 Depleted; loyalty −1,000 then +1,489 earned; Confirmed/Paid; marked shipped (Local courier, TEST00151) → delivered → receipt RCP-IND-261222-00151; buyer timeline "Package delivered". ❌ totals don't show gift card (F102 #1534); F104 |
| Owner account security | Passkey add, sign in with passkey, Google link | Y | ✅ owner added passkey (Google Password Manager) → signed out → signed in with passkey → "Last used 23/12/2026". Adding a passkey needs a sign-in within the last 15 min (RecentSignIn), else "sign in again". F122 |
| Storefront account | Addresses, security, tickets, gift cards, loyalty, unsubscribe | C | ✅ profile edit + marketing opt-in (shows in admin segment); addresses add (autocomplete works), set default, remove; tickets; gift cards; loyalty. ⚠️ F64, F82. Unsubscribe: after F65 deploy |
| Contact | Contact form → ticket in admin | C | ✅ buyer ticket TKT-00001: admin reply → buyer sees "Store support" reply, status Resolved, reopen/close offered; ⚠️ F78, F79 |
| Merchant app | Sign in, orders, products, push | Y | |
| Storefront app | Browse, wishlist, checkout (bound to production, Phase 6) | Y | n/a — out of launch scope: white-label app built only on merchant request (owner, 22 Dec) |
| CLI | `mark8ly login`, API key create/use/revoke | C + Y | |

## Findings (issues log)

| # | Store | Step | What happened | Cause | Fix / PR | Re-test |
|---|---|---|---|---|---|---|
| F1 | S6 | sign-up email | Verification email never sent to `+in-owner` | dev mail allowlist (`DEV_RECIPIENTS`) lacked test addresses; adding them pushed MarketplaceStorefront env past 4 KB, deploy failed | secret updated; #1483 storefront reads allowlist from SSM | PASSED 23 Dec: new shopper +in-signup created on india-store, sign-up code email received (first try failed during a dev deploy, before the address was verified in sandbox) |
| F2 | all | merchant app | ~~Mobile routes disabled~~ — false alarm: startup log is stale; Cognito mobile sign-in (#1263, passkeys #1308) is mounted. Bad-password probe returns 401 (not 503) on dev and prod | misleading log/naming (`zitadel` flag, `wiring_mobile_verifier.go`) | test app in section D; tidy names after launch | — |
| F3 | S6 | payments save | "payment change owner email: owner not found": the security notice to the owner is skipped | owner email read from `store_subscriptions`, which a new store may not have yet | to investigate | — |
| F4 | all | Settings → Single sign-on | Page shows but cannot save: SSO routes unmounted under Cognito | built for Zitadel, never ported | #1484 hides it | after deploy |
| F5 | S6 | Settings → Shipping | Page verbose and confusing; Easyship shown in India; dev simulator "Mark8ly shipping" | Easyship appended to every country; simulator in dev config | guided setup + summary (in progress) | — |
| F6 | S6 | Dashboard → Store setup | "Set up a payment gateway" unticked right after Razorpay was saved | ticks later (seen ticked at 01:40) — cache/refresh lag | resolved on its own | ✅ |
| F7 | S6 | Settings → Shipping | "Watch how · 1 min" thumbnails render as empty boxes (shipping page and dashboard checklist) | to investigate | revisit | — |
| F8 | S6 | Settings → Shipping | Page subtitle still old copy ("record tracking for orders you deliver yourself") | copy | revisit | — |
| F9 | S6 | Product → Tax → GST rate | Slabs offered 0/3/5/12/18/28%; India moved to 0/5/18/40% (GST 2.0, Sept 2025) — 12% and 28% are gone, 40% missing (3% stays for gold). Verify rates before launch | outdated list | revisit | — |
| F10 | S6 | Storefront header | Store name shows as typed ("india store", lower case) — fine, merchant input | — | none | — |
| F11 | S6 | Storefront sign-up / reset code | Code box plain text, unlike admin | style drift | #1488 | PASSED 23 Dec: sign-up code and forgot-password reset code received for +in-signup; new password works |
| F12 | S6 | Checkout → address | Default saved address shown but not pre-selected; empty new-address form open | UX | revisit | — |
| F13 | S6 | Checkout → shipping | Delhivery rate shows as "Standard Shipping ₹111.13, est. 7 business days" — carrier name not shown; tax shown as one line "Tax ₹74.95" (5% of 1,499) — IGST split not visible at checkout | check on invoice | revisit | — |
| F14 | S6 | Checkout → pay (Razorpay) | "Payment verification failed"; order stuck Pending though Razorpay took the test payment | verify-payment used webhook secret (Razorpay signs with API key secret); `payment.captured` dropped as duplicate of `payment.authorized` (same event id) | #1486 | PASSED: orders 00251/00252 paid via Razorpay 23 Dec |
| F15 | S6 | Checkout → payment | Radio shown with only Razorpay | — | #1487 | PASSED: orders 00251/00252 paid via Razorpay 23 Dec |
| F16 | S6 | Storefront order page | Unpaid order timeline ends on "Order placed" | no unpaid state | #1488 adds "Awaiting payment" | PASSED 23 Dec: unpaid order 00253 (+in-signup) shows "Awaiting payment", "Complete your payment" + Pay now, timeline stops at Awaiting payment |
| F17 | S6 | Product → Options | Adding Size options turned the product's stock (3) into 0 for every variant; merchant must re-enter stock | variants regenerate without carrying stock | revisit: copy stock to first variant or warn | — |
| F18 | S6 | Product → Variants | After reload variants list as L, S, M (not the S, M, L entered) | ordering by id/created_at | revisit | — |
| F19 | S6 | Marketing → Campaign → Send now | With no opted-in customers the send returns 422 "zero recipients" (correct: opt-in enforced) but the admin says only "Campaign created but failed to send" | message not specific | revisit: say "No customers have opted in to marketing emails yet" | — |
| F20 | S6 | Gift card detail | Transaction date shown US-style (12/21/2026) in an India store | locale | revisit | — |
| F21 | S6 | Staff invite → accept | Invitee got "Missing token" after pressing the button | form submitted natively before hydration: GET without token, password + confirmation in the URL | #1489 (POST + hydration guard) | ✅ verified on dev |
| F22 | S6 | Webhook deliveries | Failed delivery shows the endpoint's raw HTML body; one product save produced 2 product.updated deliveries | display / duplicate event | revisit | — |
| F23 | S6 | Cancel unpaid order (shopper) | Order cancelled, but saree stock stayed 9 (was 10) | no restock on cancel; only in-store refunds restocked | #1490 | PASSED 23 Dec: shopper cancelled unpaid 00253 with reason; Cancelled chip + timeline; "Order cancelled" toast |
| F24 | S6 | Unpaid order | Invoice number INV-IND-261221-00001 issued and PDF downloadable while unpaid, and still after cancel | invoice created at order placement | revisit: issue on payment; for India GST a cancelled invoice needs a credit note | — |
| F25 | S6 | Cancelled order page | After cancel the timeline still ends on "Order placed"; no "Cancelled" step shown to the shopper | cancel event not on shopper timeline | revisit | — |
| F26 | S6 | Shopper ticket reply | Merchant reply shown to the shopper signed with the owner's personal email | author email used as display name | #1491 (API sends no staff name; UI "Store support") | ✅ verified on dev |
| F27 | S6 | Admin → Support → Tickets | Shopper tickets and merchant↔Mark8ly tickets share one list described as "communicate with the platform team" | two kinds in one inbox | revisit: separate "Customer messages" | — |
| F28 | S6 | Storefront product | No wishlist and no "notify me when back in stock" (size L out of stock shows only a disabled button) | not built | remove from test plan or build after launch | — |
| F29 | S6 | Cart | Size S has 2 in stock but the cart accepts 3 and checkout shows "Items reserved" with no warning; the cart line also doesn't show the size | cart qty not capped by stock; variant name missing on line | revisit (checkout should still refuse on Place order — not tested) | — |
| F30 | S6 | Shop page | `/products?q=kurta` ignores `q` (search box uses `search=`) | param name | revisit | — |
| F31 | S6 | Loyalty defaults | Defaults give 100 sign-up points worth ₹1 (₹0.01 per point) — shopper sees "Use 100 points · worth ₹1.00" | default value per point too low for INR | revisit defaults per currency | — |
| F32 | S6 | Dashboard → Store setup | "Make your first sale" ticked although the only order was unpaid and cancelled; "Customize your theme" ticked after only editing the return policy | checklist counts any order / any branding save | revisit | — |
| F33 | S6 | Dashboard → Low stock | Kurta size L (0 in stock) missing from low-stock alerts while S (2) and M (1) show | zero excluded | revisit | — |
| F34 | S6 | Settings → Audit logs | Owner actions coupon.created, gift_card.issued, staff.invited, review.approved show user "System"; the shopper's order cancellation is not listed | actor not passed on those writes; no order.cancelled audit | revisit | — |
| F35 | S6 | Checkout | One delivery rate still shown as a radio with "Choose a delivery option" | no single-rate case | #1492: plain line; single payment method loses its box too | ✅ verified: no radios, no "Choose a delivery option" |
| F36 | S6 | Order page timeline | Paid order's third step reads "Order status updated" | generic label for status_changed | #1493: "Order confirmed" / fulfilled / cancelled | PASSED 23 Dec: order 00251 timeline |
| F37 | S6 | Invoice email | Buyer got the invoice email twice, a second apart | Razorpay sends authorized + captured; the no-op second confirm still re-sent invoice, notifications, loyalty | #1494: return after the no-op | PASSED 23 Dec: invoice re-sent once, one email |
| F38 | S6 | Invoice email | Attached PDF opens blank (6,640 bytes vs 4,412 downloaded; 1,043 U+FFFD, CRLF) | SES attachment had no transfer encoding, sent as text | #1494: base64; Resend already base64 | ✅ verified: 01:01 email PDF 4,412 bytes, intact, readable |
| F39 | all | CI | Every PR blocked by `audit:dependencies` (papaparse, parse5, plist advisories published 22 Dec) | new npm advisories | #1495: overrides for papaparse and parse5 8; parse5 7 (mobile jest) and plist (Expo tooling) allowlisted | CI green on #1492–#1494 |
| F40 | S6 | Order page as staff | "Delivery settings could not be loaded" instead of the shipment form | `GET /settings/delivery` gated admin; staff fulfil orders | #1496: GET staff, writes admin | PASSED 23 Dec as +in-staff: order 00251 shows Shipping section (courier, tracking, Edit tracking), no load error; no refund/cancel actions for staff |
| F41 | S6 | Invoice PDF | Item shows a UUID under its name (also on admin order page) | checkout sent variant id as `sku_snapshot`, server kept it | #1497: server snapshots catalogue SKU | next order |
| F42 | S6 | Invoice PDF | ₹ printed as "¹"; total lost its symbol; "№" dropped | built-in PDF fonts lack ₹/№ | #1497: print "INR 899.00", "No." | ✅ verified 01:29 email PDF |
| F43 | S6 | Invoice PDF | Invoice no., date, order stacked label-over-value | layout | #1497: one line each | ✅ verified 01:29 email PDF |
| F44 | S6 | Invoice email | Email invoice after the #1494 deploy did not arrive | no request reached the API after 00:31 (only the 00:09 one); a POST at 01:01 sent fine | not reproduced; watch for it | — |
| F45 | S6 | Invoice PDF (admin download) | Store line shows owner's personal email | admin route passed the signed-in user's email (Support email is "Not set"); admin has its own PDF renderer that #1497 missed | #1502: support email or none; admin renderer gets #1497 fixes | PASSED 23 Dec (as staff): invoice and receipt PDF return 200 application/pdf; PDF contents not re-read |
| F46 | S6 | Invoice PDF | Tax ₹0.00 on the Kurta order | Kurta has no HSN or GST rate (the Saree has 5208 / 5%), so no tax applied; no store-wide default rate | test data; decide whether India stores need a default GST rate | — |
| F47 | S6 | Delhivery cancel | Cancel showed "carrier rejected the cancellation" but Delhivery One shows AWB 47763810000173 Cancelled; label buttons stay | live reply is XML `<status>True</status>`; only "Success" was accepted | #1499, #1501 (shows reply), #1503 (accept True) | ✅ verified: retry on 00051 → "Done" |
| F48 | S6 | Delhivery create | Creating the label also booked pickup 346114518 (23 Dec 19:30–23:30); cancelling the AWB leaves the pickup scheduled with 0 packages | auto-schedule on create; cancel deliberately leaves pickups | #1500 (option a): label no longer books a pickup; "Schedule pickup" on the order. Pickup 346114518 cancelled by hand in Delhivery One | PASSED 23 Dec: live AWB 47763810000206 on 00051, no pickup booked; cancelled (owner confirmed Cancelled in Delhivery One) |
| F49 | S6 | Admin search | "gst" finds nothing; Tax page only under "tax" | no GST synonym | revisit (add GST/VAT keywords to Tax) | — |
| F50 | S6 | Order shipping panel | After a successful cancel the panel still showed pending, old pickup, label/email/tracking/status buttons; copy said "Pickup cancelled" | panel ignored cancel state | #1504: Cancelled + Remove shipment only | ✅ re-tested 22 Dec: cancel shows "cancelled" + Remove only |
| F51 | S6 | Delhivery re-ship | After cancelling and removing the shipment, a new label failed: "Could not confirm label creation"; nothing created at Delhivery | Delhivery rejects a reused order id (FAQ "Duplicate Order Id"); we always sent the order UUID. Same wall for a 2nd warehouse | #1505: id-2, id-3 per attempt (Delhivery only) | ✅ re-tested 22 Dec: new label AWB 47763810000184 created, no pickup booked; cancelled + removed |
| F52 | S6 | Delhivery cancel | Log: "shipmentcancel: release allocations failed" after the cancel | UPDATE set `updated_at`, a column order_allocations does not have (42703) — failed on every cancel | #1506 | ✅ re-tested 22 Dec: log "allocations released for re-labelling" (1) |
| F53 | S6 | Delhivery re-label | New label after a cancelled one worked, but panel warned "could not be marked fulfilled: invalid_transition fulfilled → fulfilled" | fulfilment status stays fulfilled after a cancel (terminal); MarkFulfillmentComplete was not idempotent | #1507 | ✅ re-tested: AWB 47763810000195 created, no warning, no pickup |
| F54 | S6 | Checkout (phone, guest) | Clearing the PIN code made shipping "Free" and left Place order enabled | Delhivery prices an empty d_pin at ₹0; adapter passed it through; no PIN check | #1508 | ✅ re-tested: no PIN → "Enter a valid 6-digit PIN code", Place order disabled; with PIN ₹56.78 |
| F55 | S6 | Checkout | State is optional for India (Place order enabled with "Select state"); the GST invoice place of supply would be blank | no blocker for region | revisit (owner decision) | — |
| F56 | S6 | Storefront phone width (390px) | Home, Shop, product, cart, checkout: no sideways scroll; rates, 18% GST and single delivery line all show. Minor: big empty space above the home hero | — | ✅ pass (minor noted) | — |
| F57 | S6 | Admin during a deploy | Page open across a deploy showed "Something went wrong / Unexpected error" | Next.js "Failed to find Server Action … older or newer deployment" (old page, new build) | revisit: auto-reload on this error; workaround hard refresh | — |
| F58 | S6 | Order 00051 after cancel + remove | Progress bar still shows Fulfilled (22 Dec) and Shipped as current, with no shipment on the order | fulfillment_status stays "fulfilled" (terminal) when a shipment is cancelled; only allocations are freed (#1506) | #1509 (owner asked to fix) | ✅ re-tested: after cancel, Fulfilled lost its date and Shipped is no longer current; removed cleanly |
| F59 | S6 | Back-in-stock | API `notify_me` exists but no "Notify me" control on the web product page (out-of-stock sizes are just disabled) or in the storefront app | UI never built | revisit (owner decision) | — |
| F60 | S6 | Customers: block | Blocked buyer could still check out (signed in or as guest, same email); Account > Orders said "Unable to load your orders… try again later" | checkout never checked block status; storefront ignored the 403 message | #1510 | ✅ re-tested: blocked buyer → Orders "Your account has been suspended…", Place order refused with the store message, no payment opened; unblocked after |
| F61 | S6 | Customers: detail/list | Total spent ₹2,640.86 included cancelled order 00001 (₹1,685.08) | stats summed every order; Analytics already excludes cancelled and subtracts refunds | #1511 | ✅ re-tested: Test Buyer total spent ₹955.78 (cancelled order left out) |
| F62 | S6 | Customers | No export button; customer detail has no order list or loyalty balance | not built | revisit (owner decision) | — |
| F63 | S6 | Segments | "Has placed an order" segment showed 0 members with a 2-order buyer; nothing explains why | engine counts only marketing opt-in customers (correct for consent) but the page never says so. Also: rules limited to all / loyalty tier / has ordered / inactive N days (no tag, spend or location rules) | #1512 (copy); rule types revisit | ✅ re-tested: segments page says counts include only opted-in customers |
| F64 | S6 | Storefront account: profile | Profile saved phone "+91 98200 123459820012345" (doubled paste) | only max=40 on phone; generic "Couldn't save profile" on errors | #1513 | ✅ re-tested: "call me maybe" refused with "Enter a valid phone number"; valid number saves |
| F65 | S6 | Campaigns: send | **Blocker.** "Send now" to a 1-member segment → Paused, 0 delivered; log "no budget row; pausing for ops" | campaign email budget rows only seeded by the 1st-of-month cron; any store created after the 1st cannot send campaigns until next month | #1514 | ✅ re-tested: resumed → Sending → email arrived at +in-buyer; unsubscribe link → confirm button → unsubscribed, account opt-in unticked; re-opted in. Email showed F83, F84 |
| F66 | S6 | Campaigns: builder | No preview or "send me a test" before sending; confirm says "1 recipients"; no way to link a coupon although the promo-bar hint mentions one; possible double budget charge when audience pre-counted (admin + worker both reserve) | not built / copy / to verify | revisit | — |
| F67 | S6 | Coupons: checkout message | Below minimum: `coupon "GOLIVE100" requires a minimum purchase of 1000.00 (subtotal: 899.00)` — raw text, no ₹, admin list shows "INR 100" not ₹100 | API error string shown verbatim | revisit (copy) | — |
| F68 | S6 | Campaign promo bar | Storefront shows the promotion bar while the campaign is Paused (admin says "while this campaign is active") | bar keyed on campaign existence, not status | revisit | — |
| F69 | S6 | Gift cards: issue | Issuing with an expiry date failed; admin showed raw `marketplace-api: issueGiftCard 400: parsing time "2027-12-31" as "2006-01-02T15:04:05Z07:00"…` | form sent date-only, API parsed RFC 3339 only. Broader: admin shows raw API error strings | #1515 (date); raw-error copy revisit | ✅ re-tested: ₹50 card issued with expiry 31/12/2027 (shown 12/31/2027 — F78) |
| F70 | S6 | Gift cards: detail | No way to disable/enable a card from the admin (API has the endpoints). Minor: history dates in US format (12/22/2026) in an India store; admin-issued card listed as "PURCHASE" | UI never wired | #1516 (disable/enable); date/label revisit | ✅ re-tested: disable → storefront balance check refuses; enable → ₹50 Active again |
| F71 | S6 | Loyalty: member adjust | Debit −2,000 from 999 points → "Failed to adjust points. Please try again." Minor: history says "Order 288daaf7" not the order number; storefront Loyalty page shows no value or history | generic client message | #1517 (message); rest revisit | ✅ re-tested: −5000 refused with "This member has 1,000 points, so you can debit at most that." |
| F72 | S6 | Branding save | "Changes are live on your storefront" but tagline took ~5 min to appear | storefront caches branding + pages list 300 s, no on-demand revalidate | #1518 (60 s + honest copy) | ✅ re-tested: themes page and branding save toast say "within a minute" |
| F73 | S6 | Settings: minor polish | Tax section says "via HSN code and gst_rate fields" (dev field name); Tax ID country not pre-filled from store country; new page pre-fills title "Untitled page" and slug "untitled-1797924866891" (slug doesn't follow title); store card links india-store.mark8ly.com on dev | copy / defaults | revisit | — |
| F74 | S6 | Audit logs | 12 of 13 owner actions shown as "System"; refused promo codes logged as `subscription.promo_applied · success` | admin calls omit X-User-Email and UI prints System for any row without email; promo event never set status | #1519 | ✅ re-tested: new customer.notes_updated row shows owner email (was "Team member"); campaign resume not logged (F75) |
| F75 | S6 | Audit logs: coverage | No audit row for: store name change, notification prefs, pages, segment create, campaign send, loyalty adjust, shipment create/cancel/delete | emits never added | revisit (owner decision on scope) | — |
| F76 | S6 | Storefront order timeline | Buyer saw "Latest: Label created" ×6, "Pickup scheduled", "Order fulfilled" on order 00051 with no live shipment | timeline showed every event even after shipments were cancelled/removed and fulfilment reopened | #1520 | ✅ re-tested: order 00051 timeline now Order placed → Payment received → Order confirmed |
| F77 | S6 | Help centre search | "razorpay" found nothing though Setting Up Payments covers it; Enter in search did nothing; no GST/HSN article for India | search matched titles only; content gap | #1521 (search); GST article revisit | ✅ re-tested: "razorpay" lists 3 articles matched in body; Enter opens top one (ranked by list order, not relevance) |
| F78 | S6 | Dates/times across apps | Same events show different times: storefront ticket page in UTC, admin in the browser's zone, buyer order page header "Placed Dec 21" vs its timeline "Order placed 22 Dec, 9:51"; gift card history in US format; none use the store timezone (Asia/Kolkata) | server-rendered UTC vs client-local formatting | revisit (owner: display in store timezone everywhere?) | — |
| F79 | S6 | Support tickets | Admin ticket header "Opened … by" with no name; Tickets page says "communicate with the platform team" but lists customer tickets, and the Closed empty state says "When a customer opens a support ticket…" | admin read author_email, API sends submitted_by_*; mixed copy | #1522 (opener); copy revisit | ✅ re-tested: TKT-00002 header "Opened … by" owner email |
| F80 | S6 | Products: minor | Categories page can only feature categories (create only from the product form picker; no rename/delete); import page has no template or column guide; error report says "row 3" for the 4th line; draft products show "Draft" in the Stock column; shop listing keeps an unpublished product for up to ~1 min (card → 404) | not built / copy / 60 s cache | revisit | — |
| F81 | S6 | In-store sale (India) | Payment options are "Card (EFTPOS)", Cash, Bank transfer, Other — EFTPOS is an Australian term and there is no UPI, the most common in-person payment in India; a malformed refund amount ("1573.961573.96") does nothing with no message | AU-centric labels; no client validation message | revisit (owner: add UPI method?) | — |
| F82 | S6 | Storefront account: minor | Address "Remove" deletes immediately with no confirm/undo; Security page only lists the sign-in method (no change password, passkeys, or sign out other devices; removal "requires contacting support") | not built | revisit | — |
| F83 | S6 | Every email (campaign, order docs, gift card) | Styles carry `font-family: ZgotmplZ`; store heading/body fonts never applied | html/template rejects quoted font stacks in CSS unless typed template.CSS | #1523 | ✅ re-tested: invoice email for 00051 re-sent → font-family Source Serif 4 / Source Sans 3 stacks, no ZgotmplZ |
| F84 | S6 | Campaign email body | Heading and paragraphs ran together ("SeasonFor a limited time"); links dropped; admin preview same | campaign content went through product.Sanitize (plain text since #1087) | #1523 (bluemonday UGC policy) | ✅ re-tested: new draft "Go-live test: formatting check (draft)" from template keeps heading, paragraph and bold line (not sent) |
| F85 | S6 | Settings → Shipping → warehouse | Added warehouse with PIN "12AB" and phone "123": saved | only presence checked; carrier pickup origin would be refused by Delhivery | #1524 (IN/AU postcode + phone check, also CLI inline path) | PASSED 23 Dec: PIN "12AB" refused ("Enter a valid postcode"), phone "123" refused ("Enter a valid phone number"); nothing saved. Note: errors show under the form, not beside the field |
| F86 | S6 | Settings → Shipping → warehouse add | After "Warehouse added." the list still showed only the old warehouse; appeared after reload | router.refresh() lag; not reproduced on remove (list updated) | watch | re-check when re-adding after F85 deploy |
| F87 | S6 | Settings → Shipping → warehouses | Store's only warehouse is not marked Default ("Make default" shown) | first warehouse not flagged default; lookup falls back to oldest, so works | revisit (owner: auto-default the first warehouse?) | — |
| F88 | S6 | Settings → Webhooks → Add | URL http://localhost:8080/hook: form stuck on "Saving..." forever (nothing created) | edge WAF returns 403 for internal-looking body; server action throws; form promise never settles. Same unguarded `await action()` pattern likely in other admin forms | #1525 (webhooks); revisit: shared guard for all server-action forms? | PASSED 23 Dec: http://localhost URL shows "We couldn't save this webhook. Use a public HTTPS address…"; no hang |
| F89 | S6 | Settings → Webhooks → Deliveries | Events for a disabled webhook listed as "failed" ("subscription disabled; delivery not attempted") with Replay | recorded as failures rather than skipped | revisit (copy/status: "skipped") | — |
| F90 | S6 | Branding → SEO → JSON-LD (security) | Merchant JSON-LD rendered with JSON.stringify, `<` not escaped: `\u003c/script\u003e` passes the WAF and becomes a literal `</script>` → HTML injection on every storefront page (CSP nonce limits script) | storefront layout JsonLd bypassed StructuredData's escaping | #1526 (verified by unit test; no live probe left on dev) | PASSED (re-tested 22 Dec) |
| F91 | S6 | Branding → SEO / Policies / Advanced | Cleared JSON-LD + save → "Branding saved" but old value back on reload; same for every optional branding text field (return policy, custom CSS, tagline, footer, social links — Instagram test link cleared → came back, announcement, SEO) | client sent null for empty; API treats null as unchanged | #1527 | PASSED 23 Dec: SEO Twitter handle set → saved → reload kept; cleared → saved → reload empty |
| F92 | S6 | Settings nav / copy (minor) | Webhooks and Tax ID (GSTIN) reachable only via ⌘K search; US/Canada attestation page reachable on an India store by URL; tax page copy "HSN code and gst_rate fields"; stores page shows prod host india-store.mark8ly.com on dev; WAF-blocked branding save showed "We couldn't load these settings"; branding Homepage announcement switch and palette buttons lack proper accessible names; branding tabs are buttons, not tabs | nav/copy | revisit (owner: put Tax ID + Webhooks in settings nav?) | — |
| F93 | S6 | Order emails footer (copy) | Invoice email says "Reply to this email and someone from india store will get back to you" while Branding says support email is not set, so replies go to Mark8ly | footer copy ignores missing support email | revisit (owner: require support email, or change copy when unset?) | — |
| F94 | S6 | Admin dashboard hero | "₹2,530 this month · No change vs last month" with no sales last month | % compared this week vs last week (web + mobile label it "vs last month"); no baseline → 0% → "No change" | #1530 (month-to-date vs same span last month; "No sales this time last month to compare") | PASSED (re-tested 22 Dec) |
| F95 | S6 | Admin dashboard revenue (decision) | "Today ₹1,574" / "This month ₹2,530" include the fully refunded in-store sale; Analytics below shows Gross ₹2,530 / Net ₹956 | hero sums grand_total, refunds not subtracted (customer "Total spent" is net since F61); day/month boundaries use UTC, not store tz (F78) | revisit (owner: headline gross or net of refunds?) | — |
| F96 | S6 | Dashboard → Analytics → Reviews | "No reviews yet" / "No reviews in this period" with an approved featured review (21 Dec) | queries filtered on reviews.deleted_at, a column that doesn't exist; error ignored, zeros cached. Sales/Orders/Customers metrics also ignore query errors (correct today) | #1531 | PASSED (re-tested 22 Dec) |
| F97 | S6 | Orders + Customers lists (feature gap) | No way to export orders or customers (CSV) from admin; only audit logs export (Customers coverage row listed "export") | not built | revisit (owner: Indian sellers need an order/GST export for filing?) | — |
| F98 | S6 | Admin notification bell | Merchant bell listed the buyer's own "Order confirmed — Your payment … your order is confirmed" (×2), counted in unread; admin "Mark all read" would clear the buyer's storefront badge | store-scoped notification queries didn't exclude recipient_user_id rows | #1532 | PASSED (re-tested 22 Dec) |
| F99 | S6 | Buyer notification for 00051 | Buyer's "Order confirmed" notification created twice for one payment | handlePaymentSucceeded runs from both /payment/verify and the Razorpay webhook; Confirm is row-locked and repeat is a no-op, so cause unclear | investigate (dev logs for 00051) | ✅ 23 Dec: only 00051 (21 Dec 22:52 UTC) has two; payment webhook + verify both confirmed it before #1494 (deployed 21 Dec 23:54 UTC) stopped repeats. 00151, 00201 have one each. |
| F100 | S6 | Coupons list | GOLIVEEXPIRED (expiry 01/12/2026, past) created without warning and listed "Active"; checkout correctly refused ("coupon … has expired") | stored status never moves to expired; list/filter read stored status | #1533 | PASSED (re-tested 22 Dec) |
| F101 | S6 | Checkout / a11y (minor) | Checkout "Email me news and offers" unticked for a buyer already opted in (unticked does not opt out — safe); coupon form inputs (discount, expiry) have no accessible name | UI | revisit | — |
| F102 | S6 | Order totals (admin, buyer order page, invoice PDF) | Order 00151 (₹1,499 + ₹50 + ₹74.45 tax − ₹10 loyalty, ₹50 gift card) total ₹1,563.45 but no gift card line anywhere; buyer page also omitted discount → lines don't add up | gift card redemption only in gift_card_transactions; order views never read it | #1534 | ✅ re-tested 00151: admin and buyer totals show Discount −₹10 and Paid by gift card −₹50, adding up to ₹1,563.45 |
| F103 | S6 | Own-courier delivery naming (copy) | Owner: "Own delivery" reads wrong to a customer. App labels the group "Store delivery"; option name is merchant text (test named it "Own delivery (test)", renamed "Standard delivery") | admin placeholder/help could suggest customer-facing names | revisit (owner: is "Store delivery" right for buyers?) | — |
| F104 | S6 | Admin order after delivery | Order 00151 delivered (own courier) but order status stays "Confirmed" and "Mark fulfilled" button still offered; fulfilment column says Fulfilled | order status not advanced by shipment/delivery; two "fulfilled" concepts confuse | revisit (owner: auto-move order to Fulfilled on delivery, or hide button?) | — |
| F105 | S6 | Buyer order page timeline (owner) | Horizontal stepper with a scrollbar, labels clipped ("Package is on its w…") | overflow-x stepper | #1535 (vertical timeline) | ✅ re-tested: vertical timeline, no scrollbar |
| F106 | S6 | Buyer order page header (owner) | "Order: confirmed" + "Payment: paid" badges on a delivered order; Return button crammed beside them | internal statuses shown raw | #1535 (one status: Delivered / On its way / …, "Paid", action on right) | ✅ re-tested: header "Delivered · Paid" |
| F107 | S6 | Buyer return on personalised order (owner) | "validation_failed: personalised items can't be returned through your account — contact the store…" | handler sent err.Error() (code prefix; internal errors leaked); form offered for an order that can't be returned online | #1535 (clean message; fully personalised orders say "returns are arranged with the store" up front) | ✅ re-tested: personalised 00151 says returns are arranged with the store + Contact link; no form |
| F108 | all | Order / invoice / return numbers (GST) | India orders 00001, 00051, 00101, 00151, 00201; first return 00051 | per-store sequences CACHE 50; each new DB connection (Lambda) reserves 50 and discards the rest. Invoice numbers derive from order numbers; GST rule 46 expects consecutive serials | #1536 (migration 000216: CACHE 1) | ✅ 23 Dec: after one-off jump (00251, R-…00151), next order 00252 consecutive |
| F109 | S6 | Return number | Storefront return numbered "R-R-IND-261222-00051" | storefront prefix helper added its own "R-" | #1536 (shared order.StorePrefix) | ✅ 23 Dec: R-IND-261223-00151 |
| F110 | S6 | Admin returns inbox | Item shown as "1× a6c709a5-…" (order line id) | response had no product title | #1536 (title + SKU) | ✅ re-tested: inbox shows "Block Print Kurta – S" + SKU |
| F111 | S6 | Buyer order timeline | "Latest: return_rejected" | return events use the raw kind as description | #1537 | ✅ re-tested: timeline "Latest: Return received" |
| F112 | S6 | Returns emails (feature gap) | No email to the buyer when a return is requested, approved (pickup details), rejected or refunded; only order page + bell | return emails not built | revisit (owner: needed for launch?) | — |
| F113 | S6 | Product tax data (seller) | Kurta order 00201 charged 18% GST (store default); apparel ≤ ₹2,500 is typically 5% | product has no HSN/GST rate; default applies | test data / revisit with F46 | — |
| F114 | S6 | Admin returns inbox (blocker for returns) | Approved return has no "Mark received" or refund action; only the CLI can finish a return | admin UI never wired /received, /refunded | #1536 | ✅ re-tested: Mark received on R-…-00101 → Received; refund form prefilled ₹899.00 (refund = owner) |
| F115 | S6 | Buyer order page | "Return or Replace" still offered while a return is open (API refuses a second) | page didn't know about open returns | #1536 | ✅ re-tested: Return or Replace gone while return open; banner "Package received" |
| F116 | S6 | Buyer return banner (copy) | "Print return label" opens a return authorisation slip, not a courier label | naming | #1536 ("Print return slip") | PASSED 23 Dec (code on deployed main): banner reads "Print return slip"; link correctly hidden once the return is refunded |
| F117 | S6 | Storefront account → Security | Buyer can't change password or turn on MFA; page only lists the sign-in method ("Removing … requires contacting support") | not built for buyers | revisit (owner: buyer password change needed for launch?) | — |
| F118 | S6 | Storefront Loyalty card | Empty grey pill top-right on the points card | tier badge rendered with no tier (store has no tiers) | #1537 | ✅ re-tested: no empty pill on Loyalty card |
| F119 | S6 | Loyalty referral bonuses (config) | Referral recorded "Completed +0 / +0": referrer and referee bonuses are 0 by default, so a referral earns nothing | defaults 0 | revisit (owner: default referral bonus, or prompt merchants to set one?) | — |
| F120 | S6 | Storefront loyalty lookup (security, medium) | GET /api/checkout/loyalty/init?email= public: returned any email's points balance + referral code (confirmed on dev with no session); reveals who shops at a store | route proxied loyalty/me with the server key for any email | #1538 (session email only) | ✅ re-tested: no-session lookup with buyer email returns customer: None |
| F121 | S6 | Checkout points redemption (security, high) | Anyone at checkout could type another buyer's email and spend their loyalty points as a discount | redemption looked up the member by the body's customer_email; no session check | #1538 (must be signed in as that email) | ✅ 23 Dec: guest checkout with buyer email, points hidden |
| F122 | S6 | Admin Security (owner) | "Link Google account" button full width vs compact "Add a passkey" | shared panel w-full | #1539 | PASSED (re-tested 22 Dec) |
| F123 | S6 | Storefront Security copy (owner) | "Removing a sign-in method requires contacting support for now" above one method with nothing to remove | copy | #1539 ("How you sign in to this store.") | ✅ re-tested: "How you sign in to this store." |
| F124 | S6 | Copy entities | Buyer return banner "We&apos;ve received your return…"; admin Stores "Region &amp; currency" | HTML entities inside JS strings | #1540 | ✅ 23 Dec: banner and Stores heading read correctly |
| F125 | all | Refunds (blocker) | Refund on R-R-IND-261222-00101 failed "Status 400" | REFUND_GATEWAY_ENABLED never set in any stage | #1541 | ✅ ₹899 refunded via Razorpay |
| F126 | all | Error text | "Status 400", "marketplace-api returned 502", raw codes in toasts and forms (~30 places) | bare sentinels had no message; fallbacks printed status | #1542, #1543, #1553 | ✅ |
| F127 | S6 | Return refund amount | Pre-fill ₹899 left out ₹161.82 GST | pre-fill = unit price × qty | #1545 | ✅ R-IND-261223-00151 pre-filled and refunded ₹1,060.82 |
| F128 | all | Returns (money) | An item already returned and refunded could be returned again | request checked ordered qty only | #1545 | ✅ Return or Replace hidden after full return |
| F129 | S6 | Order timeline (owner) | 13-row list mixing delivery, two returns and a duplicated refund | single list | #1546, #1551 | ✅ tracker + card per return |
| F130 | S6 | Product page | "IN" above category chips | label "In" uppercased | #1547 | PASSED 23 Dec: label reads "Category" |
| F131 | S6 | Checkout (owner) | Errors listed under a disabled Place order button | — | #1548 inline field errors | PASSED 23 Dec: per-field errors on empty address |
| F132 | all | Guest orders | Guest order with buyer's email missing from their account | matched on account id only | #1549 | ✅ 00251 listed |
| F133 | all | Order status | Buyer list "Confirmed" for delivered/refunded; admin "Mark fulfilled" after delivery; no Shipped/Delivered dates | status stays confirmed after shipping | #1550 | ✅ list and admin dates |
| F134 | S6 | Toasts | Two toasts for one return request | form + timeline poller | #1552 | PASSED 23 Dec: added-to-cart, Branding saved, Order cancelled, Shipment cancellation requested toasts correct |
| F135 | all | Toasts and chips (owner audit) | Mixed copy, tones, duplicates; chip colours and styles disagree | — | #1553, #1554, #1555 | after deploy |
| F136 | S6 | Campaign email, plain-text part | "you&#39;ve" instead of "you've" | text envelope rendered with html/template, which re-escaped entities | #1571 (text/template + test) | PASSED 23 Dec: plain text "you've", "it's" |
| F137 | S6 | Campaign and order emails, Reply-To | Store has no contact email, so Reply-To falls back to news@news-dev… / noreply@dev… (no mailbox): a shopper's reply bounces | StoreIdentity falls back to the platform From | #1572: owner decided 23 Dec — order emails fall back to the owner sign-in email; campaigns need a store support email first | PASSED 23 Dec: no support email → warning + Send disabled; after adding one → "Replies go to …", sent 1/1, footer "Questions: <support email>" |
| F138 | S6 | Campaign from news-dev.getmark8ly.com | Sent to Go-live test buyers (1): delivered 1/1 in about 30 s. From india-store@news-dev.getmark8ly.com, signed-by news-dev.getmark8ly.com, Gmail one-click Unsubscribe shown, unsubscribe link in footer | — | — | PASSED 23 Dec |
| F139 | S6 | Re-check of 23 Dec changes on dev | Sold-out: one "Out of stock" + notify-me form, no duplicate lines. Checkout: each empty field shows its own error + "Check highlighted details above." Sign-in/create-account redirect signed-in shopper; next=/account/orders honoured, off-site next refused. Signed-out order page: sign-in/create-account links, no order data. Confirmation page: "Manage your order" → /account/orders/<id>. Admin orders: one chip style, "Partially refunded". Re-sent invoice: ₹1,110.82, "Your invoice", no reply promise | — | — | PASSED 23 Dec |
| F140 | S6 | Order confirmation page revisited later | Still reads "Thank you for your order… will send you a confirmation" on an order since delivered and refunded | page is meant for right after checkout | #1573: thanks only while new, else "Your order" + "For details or help…go to your account." | PASSED 23 Dec: 00251 reads "Your order" + "For details or help…"; admin payment filter shows "Partially refunded", no "Authorized" |
| F141 | S6 | Branding → Identity → Support email hint | Still said replies go to Mark8ly when empty, outdated after #1572 | copy | #1574 | PASSED 23 Dec: hint ends "Campaign replies come here too." |
| F142 | S6 | Order confirmation page, paid/refunded order | "Payment status — We're confirming your payment… refresh in a moment" on 00251 (paid, delivered, partially refunded) | PaymentPrompt hid only for paid/captured | #1575 | PASSED 23 Dec: 00251 order page has no payment box |
| F143 | S6 | Storefront create account | Failure shows only "Something went wrong creating your account. Please try again." | Cognito error type is not passed to the shopper or logged by type | #1581: trigger failures → "couldn't send your verification email"; AWS error code logged; clearer fallback | PASSED 24 Dec by tests (TestRegisterEmailDeliveryFailures, customer-signup-messages) + deployed in 6e4d2dbbf; the email-step failure cannot be forced on dev, new copy is server-side |
| F144 | S6 | Razorpay window | Header says "Storefront", not the store name | checkout passed storeName "" | #1577 | PASSED 24 Dec: Razorpay header "india store" (order 00254) |
| F145 | S6 | Order page, unpaid | "Pay INR 1110.82 now" | raw currency code + amount | #1577 | PASSED 24 Dec: "Pay ₹1,110.82 now" on unpaid 00254 |
| F146 | S6 | Cancel unpaid order toast | "If you've paid, the refund goes back…" shown for an order never paid | hedged copy | #1581: unpaid → "You weren't charged for this order." | PASSED 24 Dec: cancelled unpaid 00254 → "Order cancelled — You weren't charged for this order." |
| F147 | S6 | "Watch how" links (admin) | Small video image thumbnail beside every link | owner request | #1578 (play icon) | PASSED 24 Dec: "Watch how · 1 min" shows a play icon, no image |
| F148 | S6 | Delhivery label declared value | Delhivery One shows the kurta at ₹0.00 on AWB 47763810000206 (order ₹955.78) | total_amount never sent; item prices only passed to Shiprocket | #1579 | PASSED 24 Dec: AWB 47763810000210 shows Block Print Kurta ₹899.00 in Delhivery One; label cancelled |
| F149 | S1 | Edge outage page | While dev Lambda was throttled, admin showed raw `TooManyRequestsException` JSON (HTTP 429) | outage-page.mjs only replaces 502/503/504 | fix: add 429 | open |
| F150 | S1 | New product → Categories | Enter in the category box submitted the product form ("Couldn't save — enter a valid price") | no Enter handler | #1588 | deployed, retest |
| F151 | S1 | Personalisation field | Short text kept "Upload your photo" / "A clear, well-lit photo works best." placeholders | placeholders fixed to image | #1588 (per-kind examples) | deployed, retest |
| F152 | S1 | Product variants | Adding options reset stock 15 → 0 per variant, no warning | variants generated with stock 0 | #1588 (warning when all variants 0) | deployed, retest |
| F153 | S1 | Tax, AU and other VAT/GST countries | GST added on top of shelf price at checkout (A$34.95 → +10%) | flat calculator is tax-exclusive | owner chose (a) prices include tax; Canada/US/India unchanged | in progress |
| F154 | S1 | Gift card history | Date shows US format and UTC ("12/24/2026, 1:30:37 AM") | toLocaleString without store timezone | — | open |
| F155 | S1 | Audit log | Loyalty program save and warehouse add not logged | no audit write | #1590 + #1610 | deployed (408d138cb) |
| F156 | S1 | Webhook signing-secret dialog | Secret field, Copy and Done overflow the dialog box | dialog width | — | open |
| F157 | S1 | Shipping UI | ShipStation called ShipEngine in step 3; courier cards had no visible tick; ShipStation form verbose | naming/copy | #1587 | PASSED 24 Dec (name + ticks seen on dev) |
| F158 | S1 | Native selects | Shippit warehouse picker and 4 others used the OS menu; Shippit card styled unlike other carriers; Shippit copy verbose | native `<select>` | #1589 | merged, deploying |
| F159 | S1 | ShipStation label failure | No way to mark a carrier order shipped after a failed or voided label | manual shipment allowed only for own/Easyship | Ship another way (to build) | open, blocks AU |
| F160 | S1 | ShipStation | Vague errors (key type, warehouse name clash); label failure hides ShipStation's reason; no Order # sent; void without confirm; raw service names; no delivery estimate; no balance warning | copy/data | after launch | known |
| F161 | S1 | Storefront home | "Read the story" / "About the studio" link to /pages/about, which is 404 when the merchant has no About page | theme default links | hide links when page missing | open |
| F162 | S1 | Checkout / Shippit | Shippit rates offered for an order allocated to Sydney; Shippit pickup is Kings Park, so the label can never book (generic label error) | rates quoted from config warehouse, not the fulfilling one | #1604 | deployed (408d138cb) |
| F163 | S1 | Coupon | 10% of A$58.95 kept as 5.895: chip "−AUD 5.895", total A$35.18 vs lines A$35.17 | percentage discount not rounded | #1604 | deployed (408d138cb) |
| F164 | S1 | Order confirmation | Confirmation page hides Discount and Paid by gift card lines | rows missing | #1604 | deployed (408d138cb) |
| F165 | S1 | Ship another way | Voided ShipStation label still treated as live, so Ship another way hidden | void sets cancel_status, not status | #1605 | ✅ passed on dev 25 Dec: voided label shows "cancelled", Ship another way offered, order 1 shipped by Australia Post and delivered |
| F166 | S1 | Buyer order list | Order 1 shows "On its way" while its only label is voided | status from fulfilment | — | ✅ order 1 now shows Australia Post, Delivered; still open in principle for a voided label not yet reshipped (small) |
| F167 | S1 | Warehouses | Ships-from list sorted ties by name (Kings Park first) but allocation takes default, then oldest (Sydney); orders 2–3 shipped from Sydney | different tie-breaks | #1606 | deployed (408d138cb) |
| F168 | S1 | Shippit label | First "Approve & generate label" on every Shippit order (4, 5) fails with the generic error; a retry minutes later books it | Shippit answers 422 order_not_available_to_label until it has processed a new order; we did not treat that as "not ready" and polled only ~3.5 s | #1614 polls 1 s × 8 as Shippit advises; #1607 cause logging (masked by CloudWatch data protection, cause found from Shippit docs) | ✅ passed on dev: order 8 Shippit label booked on the first click (tracking PPm2IBV0UYyKE; Shippit staging shows Aramex MS0010685125, awaiting pickup) |
| F169 | S1 | Checkout delivery | Ten courier options (both providers, add-ons) | every service listed | #1608 one option per speed (owner-approved mockup) | ✅ passed on dev 25 Dec: checkout shows Standard A$6.21 (Aramex) and Express A$9.56 (Aramex AU), cheapest preselected |
| F170 | all | Merchant emails | No new-order email to the merchant for any AU order; none sent on dev in 14 days | Bootstrap never saved the signup email; mailers skip a store with no store_subscriptions.email | #1609 | ✅ passed on dev 25 Dec: "New order M-AUS-261224-00005 on aus store" received at +au-owner |
| F171 | S1 | Refund panel | "Refundable: AUD 41.67" and review "refund AUD 10.00" instead of A$ | money not formatted | #1615 formatMoney | ✅ passed on dev: panel shows "Refundable: A$7.94" |
| F172 | S1 | Cart | Tea towel (stocked only at Sydney; Kings Park is default) shows "added to cart", then silently leaves the cart; product cannot be bought | cart holds checked only the default warehouse (checkout itself allocates across all) | #1611 hold at first warehouse with the stock | ✅ passed on dev: Natural tea towel stays in cart, checkout reserves it |
| F173 | S1 | Merchant email | New-order email for a gift-card-paid order says "for A$0.00" and sender shows "Mark8ly Billing" | amount = amount charged; shared sender name | #1617: email shows order total incl. gift card; new-order sender = store name | ✅ passed on dev: order 8 merchant email "received order M-AUS-261225-00008 for A$39.62", sender "aus store" |
| F174 | S1 | Admin order totals | Order 1 shows Refunded −A$10.00 above "Grand total A$41.67" (not net); buyer page shows "Partially refunded" with no refund line | grand total is the original total | #1616: "Net paid" line in admin, buyer order page gets Refunded + Net paid | ✅ passed on dev: order 4 admin + buyer page show Refunded −A$1.00 and Net paid A$43.24 |
| F175 | S1 | Checkout | A$0.00 order (fully paid by gift card) still goes to Stripe's hosted page for a "Complete order" click; storefront also shows "-A$41.16" with a hyphen | zero-total path not short-circuited | #1616 Unicode minus; #1620 zero-total order confirmed at checkout via the webhook confirm path (no Stripe page) | ✅ passed on dev: order 8 (gift card A$39.62 + 154 points) went straight to the confirmation page, no Stripe; minus signs on checkout summary; gift card A$58.84 → A$19.22 (debited once) |
| F176 | all | Product reviews | Review by a buyer with no profile name shows publicly as the local part of their email ("<name>+au-buyer") | name fallback used the email prefix | #1612 falls back to "Customer" | ✅ fixed for new reviews (name saved at write time); the one old dev review keeps the old name, wiped at sign-off |
| F177 | all | Transactional emails | Receipts for orders 2 and 3 and the invoice for order 5 never arrived; logs: pdf fetch, emaillog and dispatch all failed when the next request reached the instance | sends run in a goroutine after the response; Lambda freezes the instance, so the 30 s timeout expires before it resumes | #1613 bgwork: Lambda responses wait (max 15 s) for the request's background work | ✅ passed on dev: receipt RCP-AUS-261224-00002 arrived (22:49 UTC) |
| F178 | S1 | Returns | Approving a return says "Customer has been notified" but no email is sent (only a webhook event); pickup placeholder names Delhivery on an AU store | no buyer email for return status | #1617: approve/reject toasts no longer claim the customer was notified; pickup placeholder courier-neutral. No approval email (no template; separate work) | ✅ passed on dev: approve toast "Return approved" only; pickup placeholder "e.g. Courier and tracking number…" (approval email still not sent: separate work) |
| F179 | S1 | Product stock | After "Save stock" the variant row summary is stale ("5 unassigned" / "0 units" until reload) | row not refreshed | #1618: row summary uses the saved breakdown | ✅ passed on dev after #1623 (follow-up: #1618 reset on the refresh prop): Kings Park 0→1 → row "Stock, 5 units — Kings Park, Sydney" without reload; reset to 0 |
| F180 | S1 | Branding | Tagline took ~5 min to show on the storefront; page says "within a minute" | first visit served a stale cached page | #1618: copy says "within a few minutes"; real fix (on-demand revalidate) left for after launch | merged (copy only); proper fix after launch |
| F181 | S1 | Returns | Refund issued from a return (R-AUS-261224-00001, A$34.95) sends the buyer no email; order-page refunds do | ReturnsHandler.MarkRefunded never calls the refund mailer | #1619 return refund sends the refund email (not on retries) | ✅ passed on dev: R-AUS-261225-00002 (order 4, A$1.00, owner amount) → "Partial refund issued… A$1.00" email to buyer 00:37 UTC |
| F182 | all | Checkout (security) | Checkout trusted the request's discount_total when no coupon was applied: a crafted request could set it to the subtotal and pay only shipping + tax. Web storefront never sends it to checkout. Prod runs the same code. | client value used as the discount | #1621 discount = server-validated coupon + points only; test RED (total 0) → GREEN | ✅ passed on dev (529198c): checkout sent discount_total 24.00 = subtotal, server charged A$31.38 (Stripe asked A$31.38); unpaid test order M-AUS-261225-00007 left pending |
| F183 | all (not IN) | Checkout shipping rates | Sentry MARK8LY-API-5: 17× 503 "Shipping rates are temporarily unavailable", 14 of them in one burst 13:00–13:10 UTC 24 Dec just before order 3; every later checkout quoted fine. Both ShipStation and Shippit declined each request. | Checkout re-quotes (400 ms debounce) once street + city are filled; the postcode is only validated for India, so each keystroke of a half-typed AU postcode/state is sent and no carrier can quote it. Buyer sees the "unavailable" message flash while typing. | #1624 readyForRates(): quote only with a full postcode (fixed formats per country; HK none) and the state for AU/US/CA; API 503 unchanged (now means a real carrier problem) | ✅ passed on dev (67a5e54): street + city + "20" → no rates call; "2000" without state → none; NSW picked → one call, 200, Standard Aramex A$6.21 / Express Aramex AU A$9.56 |
| F184 | S2 | TaxJar settings | "Failed to save TaxJar configuration" on first save; TaxJar block styled unlike the Stripe card | models write deleted_at, which tax_provider_configs lacks (Postgres 42703) | #1627 drops the field + integration test RED→GREEN; TaxJar now a ProviderCard like Stripe; #1628 regenerates the CLI contract (#1627 broke cli-contract-check on main) | ✅ passed on dev 25 Dec: #1627 merged (9265c4c) and deployed; owner saved the sandbox token, card shows Active · Test mode. #1628 (CLI contract line number) merged |
| F185 | S2 | ShipStation connect | "Your ShipStation plan does not include this API operation" with the same Live key that worked on AU | publishing the warehouse calls POST /v2/warehouses, which this plan lacks; AU matched an existing ShipStation warehouse so never created one. Rates and labels send ship_from, so no ShipStation warehouse is needed | owner saved with "add warehouse" unticked; copy/default to review | open (small) |
| F186 | S2 | Add warehouse form | Address autocomplete replaced city/postcode (New York 10118 → Brentwood 11717) and left State blank; after save the list still said "No warehouses yet" until reload | autocomplete fill; list not refreshed | — | open |
| F187 | S2 | Product shipping fields | US store asks weight in kg and dimensions in cm | units not localised | — | open (small) |
| F188 | S2 | Product variants | Product weight typed in the same save that created the first option was dropped; all variants got 0 kg (rates then use 0 or the fallback) | variant generation ignores the pending product weight | — | open |
| F189 | all | Storefront prices | US store: "$32.00" in the shop list, "US$32.00" on the product page; React #418 hydration warnings | 12 call sites format with the browser locale (undefined) or en-US, so output depends on the shopper and differs server vs client | #1629 moneyLocale(currency) everywhere (the #1601 receipt map) + test | ✅ #1629 merged and deployed (0205cae); storefront shows $24.95 |
| F190 | all | Admin navigation | Webhooks has no menu entry (Settings lists Stores … Billing); reachable only by ⌘K search or URL. Pages lives under Branding → Pages, Tax ID under ⌘K only | never added to admin-navigation.ts | — | ✅ passed on dev 25 Dec (0205cae): Webhooks in Settings menu; Payments & tax shows Payments / Payment gateway then Tax / Tax strategy, no strategy row for TaxJar |
| F191 | S2 | Checkout tax (TaxJar) | Every checkout tax quote failed ("tax preview failed"); Tax line stayed "Enter address" | settings save mode "test" but the calculator sends only "sandbox" to api.sandbox.taxjar.com, so a sandbox token hit the live API | #1631 "test" selects the sandbox + unit test RED→GREEN | ✅ verified with F195 on dev 25 Dec (56e5bba) |
| F192 | S2 | Checkout rates (ShipStation) | Brooklyn NY 11238 from New York 10118: "We couldn't get a live rate"; test connection OK | ShipStation GetRates failed (cause masked, F0); the shared ShipStation account was set up for AU (Aramex AU / Australia Post) and likely has no US carrier | Cause confirmed 25 Dec: the shared ShipStation account is Australian (ship-from Kings Park NSW) and its carriers are CouriersPlease, Aramex AU, PARCELPOINT (AU domestic) and GlobalPost (international from AU, no services selected); none quotes a US domestic parcel. Not a code bug | ✅ waived by owner 25 Dec: skip US ShipStation testing; owner approves S2 sign-off without it (ShipStation proven on AU). S2 ships via flat-rate own courier |
| F193 | S2 | Checkout tax (TaxJar) | After #1631 the call reaches TaxJar but tax preview still fails (hidden: checkout drops the $0 Tax line) | TaxJar response structs did not match the documented /v2/taxes shape: tax.shipping is a number (decoded as object, so every response failed), breakdown fields misnamed, no special-district line, shipping line double-counted | #1632 decode documented fields + test with TaxJar docs example RED→GREEN | ✅ verified with F195 on dev 25 Dec (56e5bba) |
| F194 | S2 | Branding logo upload | Logo preview shows a broken image straight after upload; fine after save + reload, storefront OK | not investigated (CDN object likely not readable for a moment after upload) | small, copy/UX | open (small) |
| F195 | S2 | Checkout tax (TaxJar) | After #1632 deployed, TaxJar answers OK but Brooklyn NY order from a NY store gets $0 tax | tax origin came only from the active carrier config's warehouse_id and carried only the state; us-store's configs link no warehouse, so TaxJar got no origin / no nexus | #1633 origin = linked or default warehouse with state, ZIP, city, street + integration test RED→GREEN | ✅ #1633 merged and deployed (56e5bba); Brooklyn NY 11238 preview: $2.83 on $24.95 + $6.95 shipping = 8.875% (NY taxes shipping) |
| F196 | S3 | Settings → Stores | Dev shows store URL as uk-store.mark8ly.com (prod host) instead of uk-store.dev.mark8ly.com | StoresList/TeamSettings hardcode `{slug}.mark8ly.com` | dev-only display; prod correct | open, not blocking |
| F197 | S3 | Payments → Connect Stripe → Test connection | "Stripe has not enabled both payments and payouts" | newest Connect test account is country AU, details not submitted (onboarding not completed); OAuth link sends no `stripe_user[country]`, so Stripe defaults to the platform country (AU) | prefill country (and email) from the store in StartStripeConnect; owner reconnects choosing "Skip this form" | ✅ #1634 merged and deployed (04cbd1a). Owner's current connected account is AU (connected before the fix); works for GBP test payments |
| F198 | S3 | Warehouse form | Contact email labelled "(optional)" but Easyship refuses to connect without it | label copy | #1634: label no longer optional, hint added | ✅ #1634 merged and deployed (04cbd1a) |
| F199 | S3 | Easyship live quotes | Product category "Candles" quotes fine in sandbox only because the code substitutes home_decor in test mode; in live mode any product whose category web address is not one of Easyship's item categories gets no Easyship rate, and nothing in admin tells the merchant | easyship_catalog.go needs an Easyship category per item | decision needed: map store categories to Easyship categories (or a default) before live | ✅ #1635 + #1637 deployed |
| F200 | S3 | Checkout country | Country dropdown not locked to United Kingdom (India/AU/US were locked) | shipping-options listed every country for Easyship (#1411) and rates quoted Easyship abroad | Easyship ships within the store country like every carrier | ✅ #1636 deployed; Paris gets no rates |
| F201 | S3 | Order → Shipping (Easyship store) | To record tracking an Easyship-only seller must first add a courier under "Your own courier"; Easyship status sync shows label/pickup state but does not record tracking or send the shipped email | Easyship tracking is dashboard-only by design | post-launch: pull tracking from Easyship once a label is bought | open, not blocking |
| F0 | all | logs | Log `level` field shows `[REDACTED]` (AWS Name identifier) | log data protection | after launch | — |

## Country unlock (26 Dec 2026)

Rule (owner): a seller country opens when Stripe or Razorpay supports sellers there AND at least one tested carrier (ShipStation, Easyship, Delhivery, Shippit) ships from it. 42 countries; matrix in `2026-12-26-country-matrix.md`.

| PR | What | Dev |
|---|---|---|
| #1638 | Belgium, Hong Kong, Singapore (Stripe + Easyship); SG 9% GST inclusive; BE 21% VAT; HK no tax; sign-up time zones IE/BE/HK; checkout shows country names | ✅ deployed |
| #1639 | 27 Stripe + Easyship countries: 20 EU + NO, CH, JP, MY, TH, AE, MX; VAT/GST inclusive at standard rate (MY 0%, SST not added by retailers); VIES for EU (Greece = EL) | ✅ deployed |
| #1641 | Ireland missing from sign-up (no locations seed row); seeded + test that every sign-up country is seeded | ✅ deployed |

Onboarding check on dev (26 Dec, after #1641): country dropdown lists all 42; picking a country fills its currency (IE €, GR €, SE kr, JP ¥, AE د.إ). Every sign-up country has a seeded currency (JPY 0 decimals, BG EUR). "42 seller countries unlocked" posted to #mark8ly-supports as the mark8ly app (HTTP 200).

| Finding | Area | Issue | Fix | Status |
|---|---|---|---|---|
| F202 | Sign-up | Ireland not offered: form lists only countries in the locations seed; #1638 seeded Europe/Dublin but not IE | #1641 | ✅ deployed, IE listed with EUR |
| F203 | Checkout | Region field always "State / Region" (Canada smoke) | #1643 per-country label | auto-merge on |

## Mobile admin (26 Dec 2026)

Local GitHub builds (Expo cloud credits used up until 1 Jan 2027), dev API (https://api.dev.mark8ly.com):
- First runs (25 Dec) failed during a GitHub outage: iOS got no macOS runner; Android could not download a Gradle plugin. Re-runs passed: Android dev-apk (install link on the EAS build page), iOS dev-testflight submitted to TestFlight.

| Finding | Area | Issue | Cause | Fix | Status |
|---|---|---|---|---|---|
| F204 | Sign-in / store gate (iOS) | Signed in to Bondi, session lapsed, signed in to aus-store: dashboard flickered, other tabs bounced to it; after killing the app "Couldn't load your store" with Retry looping | Under Zitadel `user` is always null, so the identity-change reset never ran and the old store stayed in memory; its 404 made the client drop the store AND the tenant, after which GET /stores always failed; error screen had only Retry | #1642: reset cache + store when a session ends; dropping a store keeps the tenant; Sign out on the error screen; tests (1781 pass) | ✅ verified by owner 26 Dec on iOS dev build 1.0.0 (42): signed out and signed in to aus-store |

Builds with #1642: iOS 1.0.0 (42) on TestFlight; Android https://expo.dev/accounts/tesserix-org/projects/mark8ly-admin/builds/0dcbf101-7a51-425c-9613-203d38751ed4
Owner 26 Dec: sign out and sign in to aus-store works on iOS (F204 passed). Still to check: Bondi switch, main tabs, Android.

## App Store review history (checked 26 Dec 2026)

Apple's message text is hidden in App Store Connect for withdrawn submissions and the emails only say "there's an issue", so this is rebuilt from the version history, the owner's Slack notes of 27 Oct, and the repo.

| When | Guideline | Meaning | Status |
|---|---|---|---|
| Aug–Oct, several rounds | 3.1.1 Payments | app seen as selling or linking to a paid plan outside in-app purchase | fixed: no plan, price or buy link in the app (#1037 removed the last); re-checked 26 Dec |
| Oct | 2.1 Information needed | demo account, notes, screen recording | notes in `docs/mobile/APP-REVIEW-NOTES.md`; demo account since Sept; recording not done |
| 27 + 29 Oct | 4.3 Spam + 4.2.6 template apps | Mark8ly, Roamie and CivicLens rejected within minutes for the same reason | open: an account-level judgement, not Mark8ly's code |

**The account flag.** Before 27 Oct Roamie's automated pipeline submitted 1.1.6 for review 10+ times in a week and pulled each one; CivicLens did the same on a smaller scale. To App Review that reads as an app factory, so all three apps on the account were rejected together. Mark8ly had been submitted once (14 Oct) and was waiting. Not a ban: resubmission is open, but every submission from the account is read against that history.

To pass first time:
1. No other app submitted for review from the account until Mark8ly is approved (TestFlight uploads are fine). Roamie and Fe3dr pipelines pushed builds this week.
2. Review notes open with: one app that every merchant signs in to; nothing generated or branded per merchant; storefront apps are not part of this submission.
3. Consider a "Meet with Apple" App Review call before submitting; if 4.3 comes back, appeal to the App Review Board.
4. Screen recording on a physical iPhone from the production build (owner).
5. Drop `NSCameraUsageDescription`: no screen opens the camera (5.1.1 risk).
6. App Privacy: add Diagnostics (Sentry crash data) (owner).
7. Demo account `demo+appreview@mark8ly.com` signs in on the production build with no emailed code.
8. Paste the repo notes over the live field (it says "Settings" for the More tab) and select the new production build, not build 25.

## Production promotion (done 27 Dec, see below)

- Prod needs only the platform Stripe (platform fees), already live. Carrier accounts (Easyship, ShipStation, Shippit, Delhivery) and payment accounts are the sellers' own; prod uses live Easyship mode automatically.
- After the mobile check: run `promote-prod.yml` (promotes the newest main commit deployed on dev: 42 countries, #1641, #1642, #1643). Its release job reads the latest `vX.Y.Z` tag; confirm the new `v1.27.x` on Releases.
- Then production App Store / Play Store builds (profile `production`).
- Release notes after launch (freeze decision).

## Countries, prod promotion, mobile submission (26–27 Dec 2026)

- Store countries back to the original 12 (#1653; migration 224 closes the 30 Easyship-only countries, none had sign-ups). CI test fix in the same PR. Prod promotion run 51909547593; no new stable CLI tag (still 1.27.24). Onboarding on dev and prod shows the 12.
- Bondi demo store: 12 product photos swapped for compressed JPEGs; 7 lifestyle PNGs (≈4 MB) remain. Owner's test orders anonymised in prod (5 orders, 6 addresses), blocked customer record deleted.
- Review account `demo+appreview@mark8ly.com` is ADMIN on The Bondi Store; owner signed in on web and Android.
- Android: production 1.0.0 (build 16) replaces build 13; new phone screenshots (AI label on feature graphic, dashboard, products); Data safety; sign-in details → demo+appreview. Sent for review 27 Dec 1:48 AM; **published 27 Dec** (submission 7: Production, Store Listing, App Content).
- iOS: build 1.0.0 (43), sign-in demo+appreview (owner tested login), review notes say "free companion app" under 3.1.3 (last rejection 28 Oct was 3.1.1/3.1.3(c)). **Submitted by owner 27 Dec.**

## S5 Canada smoke (25 Dec 2026)

Why: Canada is the only non-US country that adds tax at checkout (flat 5% GST) and has provinces. Not a full pass.
Known gap: flat 5% is federal GST only; HST provinces (ON 13%, Atlantic 15%) and PST provinces are under-charged. **Owner decision 26 Dec: 5% is fine, Canada opens at launch as is.**

| Check | Result |
|---|---|
| Sign-up (CAD, Canadian time zone) | ✅ canada-store, CAD, America/Toronto (`+nz-owner`; SES sandbox has no `+ca-` identity) |
| Product price shows C$ / CAD correctly | ✅ Maple Syrup Gift Box shows CA$40.00; warehouse Toronto (290 Bremner Blvd, ON); own courier Standard CA$10 |
| Checkout province field and country lock | ✅ country locked to Canada ("Only destination served"); all 13 provinces/territories listed. Minor: field labelled "State / Region", placeholder "Select state" → #1643 labels it "Province or territory" (UK/IE "County", AU "State or territory", US/IN/MY/MX "State") |
| Tax line: 5% GST added on top | ✅ CA$40 + CA$10 shipping → tax CA$2.50 (5% incl. shipping), total CA$52.50; Ontario and Alberta both 5% (HST gap confirmed) |
| Stripe connect link carries country CA | ✅ connected account acct_…K8WI0 is country CA, CAD (#1634). Test connection fails: blank account, payments/payouts off (same as F197) |

## S3 United Kingdom — signed off (owner, 26 Dec 2026)

Owner decisions 25 Dec:
- Skip features already signed off on S1/S2/S6 (account, reviews, back-in-stock, contact, mobile, staff, billing card, coupon, gift card, returns/refunds). Returns and refunds have no Easyship code path (pickup is a free-text note; refunds go through Stripe).
- UK ShipStation not tested: the shared ShipStation account carries AU couriers only; Easyship covers UK shipping.
- Easyship item type: seller chooses per category; unset declares home decor (F199).
- Checkout country locks to the store country for Easyship too (F200).
- After the fixes deploy, Claude verifies and posts the sign-off as the mark8ly app (owner, 25 Dec).

| Check | Result |
|---|---|
| Sign-up | ✅ uk-store, GBP, Europe/London (`+uk-owner`) |
| Warehouse | ✅ London Warehouse, 25 Tanner Street SE1 3LE, default; pickup contact email added (required by Easyship, F198) |
| Stripe Connect | ✅ Test connection passes. Connected account is AU-registered (connected before #1634); charges GBP fine. First attempt used Stripe's "Use blank account", which has payments off (F197) |
| Easyship sandbox | ✅ connected; rates London→London: Evri £3.89, Royal Mail Tracked 48 £3.61, ParcelForce Express48 £13.50 |
| Easyship item type | ✅ #1635 deployed; Candles set to Home decor, stays after reload; candle still quotes |
| VAT | ✅ 20% inclusive: £3.27 on £19.61; order 1 "Includes VAT £5.32" |
| Order 1 | ✅ M-UKS-261225-00001, Linen Cushion £28 + Evri £3.89 = £31.89, paid |
| Send to Easyship | ✅ shipment ESGB10355411 (Preparing shipment, label not created, no postage bought) |
| Mark shipped | ✅ Royal Mail TT000000001GB (courier added under own courier, no checkout option; F201) |
| Emails | ✅ invoice INV-UKS-261225-00001, shipped with tracking, owner new-order, £25 gift card |
| Coupon / gift card | created (UKTEST10, £25 to `+uk-buyer`); not redeemed, common feature |
| Checkout country locked to UK | ✅ #1636 deployed (37c756f): options list GB only; Paris gets no rates (was ParcelForce £20.30) |
| Admin dropdown for item type | ✅ #1637 deployed: admin Select; Home Decor set to Home decor, kept after reload |
| Sign-off post | ✅ posted to #mark8ly-supports as the mark8ly app, 26 Dec (Slack 200 ok) |

## S2 United States — signed off (owner, 25 Dec 2026)

- Owner signed up us-store (USD, America/New_York); Stripe Connect test connected; warehouse New York (350 5th Avenue, NY 10118) added; ShipStation saved with "add warehouse" unticked (F185); TaxJar sandbox saved after #1627 (F184).
- Section A passed: products (Soy Candle; Canvas Tote Bag 3 colours, 2 images), Candles category, About page live, USTEST10 coupon, loyalty defaults, billing (trial to 25 Mar 2027, $182/yr, save code refused), help menu, version, search, all settings/marketing pages, webhook created (order.placed → example.com).
- Guest checkout probe (Brooklyn NY 11238, no email, nothing submitted): tax quote failed (F191, #1631) and no ShipStation rate (F192).
- PRs: #1627 merged + deployed; #1628 merged; #1630 merged; #1629 and #1631 auto-merge pending.
- Flat-rate own courier added 25 Dec (Standard $6.95, 3–5 days, courier USPS); checkout lists "Store delivery (Standard)" next to ShipStation.
- Owner decision 25 Dec: US ShipStation testing skipped; S2 sign-off approved on the AU ShipStation result (F192 waived).
- Order 1 M-USS-261225-00001 placed 25 Dec by owner (+us-buyer, Brooklyn NY): paid, stock, invoice, webhook, shipped with USPS tracking all pass; tax $0 (placed before #1633).
- Gift card email "You received a gift card from us store" ($25) reached +us-buyer (Promotions tab).
- Owner decision 25 Dec: skip storefront/common pages already signed off on S1 and S6 (account, back-in-stock, reviews, contact, mobile, billing card). S2 sign-off needs only TaxJar tax correct on order 2 (tote + USTEST10 + $25 gift card).
- Order 2 M-USS-261225-00002 25 Dec: tote $32 − $3.20 USTEST10 + $6.95 + $3.17 tax − $25 gift card = $13.92, Paid. Tax, coupon, gift card all pass.
- Not yet run: section B (order lifecycle) and C storefront account checks (need `+us-buyer`), gift card, team invite (no S2 staff tag).
- Test data to wipe at sign-off: us-store products, coupon USTEST10, About page, webhook to example.com.

## S1 Australia — signed off (owner, 25 Dec 2026)

Passed on dev (25 Dec):
- Orders 1–3 shipped another way (Australia Post courier added in Your own courier, checkout options off) and marked delivered; buyer tracking shows Australia Post, Delivered; shipped emails for all three; receipt email for order 1 (2 and 3 lost: F177).
- Order 4 (Shippit, Kings Park) booked on retry; order 5 (Shippit Standard via grouped checkout) booked on retry (F168 root cause, #1614).
- Grouped checkout (#1608): Standard A$6.21 Aramex / Express A$9.56 Aramex AU, cheapest preselected.
- Loyalty: 120 points earned on delivered orders, offered at checkout (worth A$1.20).
- Gift-card-only order 5: A$100 card issued, A$41.16 applied, total A$0.00, Stripe sandbox "Complete order" (no card), confirmation shows "Paid by gift card −A$41.16" (F175 small).
- Merchant new-order email received for order 5 (F170 fixed; F173 small).
- Review: submitted → pending → approved → shows with "1 review" (F176 name leak, #1612).
- Return: buyer requested (R-AUS-261224-00001) → approved with pickup note → received → refunded A$34.95 (owner's amount, 25 Dec); order 3 shows Refunded −A$34.95. No buyer email (F181). Stripe connector cannot read the store's standard account, so Stripe-side check is the store dashboard.
- Back in stock: Charcoal set to 0, buyer subscribed, restocked → "Linen Tea Towel is back in stock" email.
- Support ticket from storefront account (TKT-00002) → merchant reply → resolved; buyer "resolved" email received.
- Branding: tagline saved, shows in storefront footer (about 5 min, not "within a minute").
- In-store sale: switched on, Sage tea towel cash A$24.00 (tendered A$50, change A$26.00) → M-AUS-261224-00006; ABN field and Card (EFTPOS) localised.
- Billing: SAVEOFFER20OFF3MONTHS refused as a promo code; cancel (survey) → scheduled to end 24 Mar 2027 → restored. Save offer not shown: by design only on monthly plans (store is annual).
- Assisted setup page and workbook downloads load; sending not repeated (same code as S6, posts a team Slack notice).

Final run (25 Dec, after #1616–#1623 deployed): order M-AUS-261225-00008 (owner) candle, Shippit Standard A$6.21, 154 points + gift card → A$0.00, no Stripe page (F175 ✅); invoice + merchant email (F173 ✅); Shippit label first click (F168 ✅); marked in transit → shipped email ✅; gift card debited once ✅. Return R-AUS-261225-00002 on order 4 → approve toast (F178 ✅) → A$1 refund → buyer email (F181 ✅); Net paid lines (F174 ✅); stock summary (F179 ✅ after #1623); forged discount charged in full (F182 ✅, unpaid test order 00007). Sentry: 4 issues, all last seen 24 Dec (Shippit label F168, Shippit connect setup, one bad order URL, 17× shipping-rates 503 13:00–15:36 24 Dec: cause not confirmed, AWS login expired). Out of sign-off (agreed): F180 on-demand revalidate, return-approved email, F166 voided-label edge, mobile zero-total. Dev sleep workflow disabled (owner, 25 Dec). **S1 signed off by owner; posted to #mark8ly-supports as the mark8ly app at 01:23 UTC 25 Dec (12:23 AEDT).**

## ShipStation — signed off (owner, 24 Dec 2026)

On dev, Live key, aus-store: connect (3 carriers, warehouse matched), 5 live AU rates at checkout (A$5.69–10.27, GST included), label MP0102074939 created, PDF downloaded, voided from Mark8ly and confirmed in ShipStation's Voided list. Test mode not needed. Real courier pickup was already proven on the old infra with ShipStation v1. Known issues: F160.

**Accepted as proven for every ShipStation country (owner, 26 Dec 2026).** US, UK and DE ShipStation runs were skipped because the shared test account carries AU couriers only (F192); the integration path is the same everywhere, and sellers bring their own ShipStation account with their own carriers.

## S6 India — signed off (owner, 24 Dec 2026)

All 138 S6 items pass on dev. Owner approved the sign-off text; posted to #mark8ly-supports as the mark8ly app at 14:11 UTC 23 Dec (01:11 AEDT 24 Dec). Deferred to production promotion: ₹1 live Razorpay payment and refund, one Delhivery pickup, news.getmark8ly.com SES records.
