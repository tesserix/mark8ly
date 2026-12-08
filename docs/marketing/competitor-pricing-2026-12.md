# Competitor pricing evidence, checked 2026-12-08

Every figure published on the comparison pages comes from the vendor's own page listed here.
Figures marked NOT PUBLISHED could not be confirmed on a vendor-owned page and are shown as "—" or left out.
Data lives in `apps/onboarding/lib/competitors.ts`; each vendor there carries its source URLs.

## Shopify Basic, global (USD)
Source: https://www.shopify.com/pricing
- Monthly US$39; yearly US$29/mo. Trial: 3 days free, then US$1/mo for 3 months.
- Third-party transaction fee 2% (Basic); 1% Grow, 0.6% Advanced. Applies when not using Shopify Payments.
- Unlimited products, custom domain, email campaigns, discount codes, gift cards, abandoned checkout recovery, shipping labels: included.
- In-person: "Accept payments with a phone or card reader" included.
- Additional staff accounts: none on Basic (5 Grow, 15 Advanced).
- NOT PUBLISHED: images per product, built-in reviews, loyalty (not on the pricing page).

## Shopify Basic, India (INR)
Source: https://www.shopify.com/in/pricing
- Monthly INR 1,994; yearly INR 1,499/mo. Third-party payment providers fee 2% (Basic). 3-day trial then INR 20/mo for 3 months.
- Feature rows identical to the global page (staff none on Basic, domain, gift cards, discount codes, email campaigns, in-person included).

## Shopify Basic, Australia (AUD)
Source: https://www.shopify.com/au/pricing
- Monthly A$56; yearly A$42/mo. 3-day trial then A$1/mo for 3 months. Third-party transaction fee 2%.
- Page does not say whether prices include GST, so the table does not say either.
- Same feature rows as global.

## Big Cartel (USD only; same prices on every region page)
Sources: https://www.bigcartel.com/pricing (redirects to /product/pricing), https://www.bigcartel.com/plans/premium, https://www.bigcartel.com/resources/help/article/unlock-premium-features (help article dated 2025-02-25)
- Platinum US$15/mo, US$144/yr; 7-day free trial. Diamond US$30/mo, US$288/yr. Pricing page: "0% transaction fees on all features on all plans."
- Products 50 / 500. Images per product 5 / 25 (help article table).
- Custom domain both. Discounts both; automatic discounts Diamond only. Abandoned cart emails Diamond only.
- Sell in person: both. Reviews via easy-install apps (Platinum list). Newsletters/pop-ups via integrations.
- NOT PUBLISHED: gift cards, loyalty, staff accounts (not listed on any Big Cartel page).
- Note: the yearly prices and product/image limits come from the help article (2025 date); the pricing page confirms US$15/US$30 monthly and 20% annual saving.

## Dukaan (INR, monthly billing, GST included as stated)
Sources: https://mydukaan.io (Plans section, monthly toggle), https://mydukaan.io/payments (fee table), https://mydukaan.io/pricing (fee FAQ; plan prices render client-side and did not appear in the fetch)
- Starter INR 299/mo: 1 store, 2 staff accounts, custom domain, 7 themes, blogs and analytics; service fee 3.99% per order.
- Growth INR 999/mo: 3 stores, 5 staff accounts, 10 premium themes, digital products, loyalty and referrals; service fee 1.99% per order.
- Service fee capped at INR 200 per order; not applied to manual orders or non-INR stores. Razorpay gateway fee (2%) is separate and listed on /payments.
- Unlimited products (Free plan list and catalogue section).
- NOT PUBLISHED: yearly prices (third-party summaries say Starter INR 2,500/yr, Growth INR 8,000/yr; the fetched page shows only "Save up to 33% on yearly billing" with the yearly toggle not rendered), discount codes / gift cards / reviews / in-person by plan.
- Third-party figures differ from the vendor page: summaries gave Starter INR 2,500/yr; the page shows INR 299/mo.

## Instamojo Starter (INR, yearly billing, GST extra as stated)
Source: https://www.instamojo.com/pricing/
- Starter INR 6,999/yr ("GST will be charged in addition"). Transaction fee 5% + INR 3. Growth INR 14,999/yr or INR 2,999/mo at 2% + INR 3 (not tabled).
- Unlimited products, custom domain linking, no Instamojo branding, 3 images per product, 3 banner images.
- "Payment gateway comes integrated with your store - no additional charges": the 5% + INR 3 is the all-in fee, so it cannot be split into a platform part and a gateway part.
- NOT PUBLISHED: monthly price for Starter; per-plan columns for discounts/reviews/gift cards (Growth list names discount coupons and abandoned cart recovery).

## Not usable
- Squarespace AU (https://www.squarespace.com/pricing?locale=en-AU): prices shown as "$19/mo" etc. with no currency stated on the fetched page, so AUD cannot be confirmed. Left out.
- Wix AU (https://www.wix.com/plans via au.wix.com): plan cards say "Price includes GST" but the prices did not render, and the page says "USD prices displayed for reference only". Left out.
- https://www.wix.com/ecommerce/pricing returned 404.
- help.bigcartel.com plans article: bot blocked; used the bigcartel.com copy of the same article.

## mark8ly column (from code)
- plangate/matrix.go PlanStarter: 1 store, 25 images per product, custom domain, gift cards, reviews, returns, shipping labels enabled, 3,000 campaign emails/mo. Products unlimited (lib/plans.ts).
- billing/trial TrialDays = 90. Prices per brief: US$19/mo, US$182/yr; INR 1,299/mo, INR 12,499/yr; A$29/mo, A$278/yr.
- Coupons (internal/coupon), loyalty (internal/loyalty, discount/loyalty_applier), in-store sale (internal/instore) are wired in cmd/marketplace-api/main.go. Roles owner/admin/staff/viewer in internal/authz/client.go.
