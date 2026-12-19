Mark8ly assisted setup - template guide (version 2026-12)

WHAT TO FILL IN
  1-categories.csv        Your category tree. parent_handle is blank for top-level categories.
  2-products.csv          One row per product. handle = lowercase letters, digits and dashes.
  3-variants-pricing.csv  One row per variant/SKU with price, compare-at price and cost.
  4-discounts.csv         Optional. type = percentage or fixed_amount.
  5-warehouses.csv        Where you ship from. Use real addresses.
  6-stock.csv             Opening stock per SKU and warehouse.

DO NOT INCLUDE
  Payment details, bank details, card numbers, passwords, API keys or shipping carrier
  credentials. You set payments and shipping up yourself inside your store.

RULES
  - Keep the header row exactly as provided. Save as .csv (UTF-8) or .xlsx.
  - Prices use plain numbers: 59.00 (no currency symbol).
  - Do not rename the files: keep the 1- to 6- prefixes.

IMAGES - use one folder called "images" with this structure:
  images/products/<product-handle>/1.jpg, 2.jpg ...   (1.jpg is the main image)
  images/categories/<category-handle>.jpg
  images/brand/logo.png, favicon.png, banner.jpg
  images/storefront/hero-1.jpg ...
  Accepted: .jpg .jpeg .png .webp .gif. Up to 15 MB each. SVG is not accepted.

YOUR DATA AND HOW LONG WE KEEP IT
  - You choose to share these files and you confirm that when you send the request.
  - Only the Mark8ly setup team (pre-sales and support) can download them, and only
    while your request is open.
  - When we mark your setup complete, team access ends automatically.
  - Your files are kept for 30 days after completion, then archived for 30 more days,
    then permanently deleted. Unsent drafts are deleted after 30 days of inactivity.
  - You can request assisted setup once per store. After that, contact Support for help.
