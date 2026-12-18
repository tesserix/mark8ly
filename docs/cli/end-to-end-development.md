# End-to-end development store with the Mark8ly CLI

This walkthrough targets **New Demo Store**, `https://new-demo-store-admin.dev.mark8ly.com/`, in AWS development account `737498657979`, region `ap-south-1`. Its public storefront is `https://new-demo-store.dev.mark8ly.com/`. Products and buyer details are synthetic. The store uses a working Stripe sandbox and can connect to real carrier APIs. No production store is changed.

## 1. Install, discover and verify versions

```sh
make cli-install
export PATH="$HOME/.local/bin:$PATH"
mark8ly version
mark8ly help
mark8ly help request
mark8ly upload --help
mark8ly schema products
mark8ly schema settings/delivery/options
```

The supported store API declarations and request/query/nested parameter types are generated from `RegisterAdmin` and its Go request/query DTOs. Each operation has `method`, `path`, optional `input`/`query`, `scope`, `transport`, examples and a source reference. `types` contains the requested operation's fields and nested types. `required`/`validation` reflect wire binding rules; the domain service also validates legal values, relationships and plan limits.

Useful focused queries:

```sh
mark8ly schema products --json | jq '.operations[] | {method,path,input,scope,transport}'
mark8ly schema products --json | jq '.types.CreateProductRequest.fields'
mark8ly schema products --json | jq '.types.CreateProductVariantInput.fields'
mark8ly schema settings/payments --json | jq '.types.paymentUpsertRequest.fields'
mark8ly schema 'products/:id/media/:mediaId'
```

Replace path placeholders with IDs returned by `get`. Keep query strings quoted. Products use `page`, `page_size`, `search` and `status`; `limit` is not their pagination parameter.

## 2. Connect exactly one store

```sh
mark8ly login https://new-demo-store-admin.dev.mark8ly.com
mark8ly status
mark8ly stores
mark8ly version --server
```

Use normal password or Google sign-in and any authenticator/email challenge. Check **Allow store configuration** for setup. Advanced order/marketing/billing/delete operations require the separate **Allow advanced store operations** consent. Approval issues one store-bound grant; backend permissions remain authoritative.

A successful new login replaces the previous local credential atomically. Every subsequent command defaults to that store, tenant and API origin. No command silently selects a prior store. Failed login preserves the current session, and missing/revoked context fails closed. `MARK8LY_CONFIG_DIR` deliberately creates a separate isolated profile; the default CLI has one active session.

The CLI checks login-page protocol support before opening the browser. `version --server` compares the protocol and shows the server version, local version and deployed source revision. A version string alone does not prove that a particular permission/plan-gated API will succeed.

## 3. Replay the complete dummy setup

The replay leaves payment and carrier credentials alone. [Configure Stripe separately](stripe-onboarding.md). The replay reports whether Stripe is configured. Verify a payment through the storefront.

The replay script downloads public sample images and performs **every store mutation through the compiled CLI**. It refuses a different store/environment and does not replace an existing payment/carrier credential.

```sh
python3 scripts/cli-demo/setup.py
python3 scripts/cli-demo/setup.py --apply
```

Without `--apply` it displays the plan. With `--apply` it configures the theme/branding, uploads logo/favicon/hero, sets a default warehouse and own-delivery options, creates two categories, three products with multiple images, six published pages and footer links. It reads the persisted records back. Existing demo handles/slugs/names are reused; failed or unknown outcomes stop the run for inspection.

The checked-in JSON fixtures are under `cli/examples/new-demo-store/`. Sample image source URLs are in `images.json`; photos come from Unsplash and the dummy monogram from placehold.co. They are demonstration assets, not merchant photography.

## 4. Store identity, theme, branding and pages

```sh
mark8ly get general
mark8ly request PATCH general --file cli/examples/new-demo-store/general.json
mark8ly request PUT branding --file cli/examples/new-demo-store/branding.json
mark8ly upload /tmp/mark8ly-cli-demo-images/logo.png --kind logo
mark8ly upload /tmp/mark8ly-cli-demo-images/logo.png --kind favicon
mark8ly upload /tmp/mark8ly-cli-demo-images/hero.jpg --kind hero
mark8ly get branding

mark8ly request POST pages --file cli/examples/new-demo-store/page-about.json
mark8ly get pages
mark8ly request PATCH pages/PAGE_ID --file page-changes.json
```

`general` accepts `name`, `timezone` and `storefront_theme`; the server derives the acting UID. Country/currency/slug are not changed by this endpoint. Theme structure comes from `packages/ui/src/storefront-theme.ts`.

The modern homepage uses `branding.homepage_content`: set its `hero.image_url`/`aside_image_url`, authored headings/CTAs and sections explicitly. The legacy `hero_image_url` upload alone does not replace an authored modern homepage recipe. Footer page links use `{label,kind:"page",page_slug}`; URL links use `{label,kind:"url",url}`. See `schema branding` for the nested footer types.

A support address ending in `.test` is intentionally rejected because it cannot receive mail; the fixture uses the reserved `example.com` domain. Courier tracking templates require `{number}`, not `{tracking_number}`. These validation rules were exercised while replaying the store.

## 5. Categories, products, variants and multiple images

```sh
mark8ly request POST categories --file cli/examples/new-demo-store/category-essentials.json
mark8ly request POST categories --file cli/examples/new-demo-store/category-adventures.json
mark8ly get categories

# Put the returned category ID in category_ids and primary_category_id first.
mark8ly request POST products --file cli/examples/new-demo-store/product-1.json
mark8ly get 'products?page=1&page_size=100'
mark8ly get products/PRODUCT_ID

mark8ly upload backpack.jpg --product PRODUCT_ID --alt 'Backpack front view' --position 0
mark8ly upload backpack-detail.jpg --product PRODUCT_ID --alt 'Backpack detail view' --position 1
mark8ly get products/PRODUCT_ID
```

Product creation requires `title` and at least one variant. Each variant needs `sku`, a valid decimal `price`, and a currency matching the store (AUD here). Optional fields include descriptions/SEO/tags, options, category IDs, weight/dimensions, stock and inventory policy. The fixture starts products as drafts, attaches images, then publishes with a PATCH.

The upload command calculates SHA-256, obtains a signed URL from the verified API, sends the file to S3 without its bearer credential, and attaches the uploaded key to the selected product. Signed URLs remain internal. A failed transfer does not attach media.

Multiple images are also supported in the initial product POST. After uploading assets through the CLI, get their same-tenant `storage_key` and `url` from product detail, then include both in the new product's `media` array:

```json
{
  "handle": "my-new-draft",
  "title": "Two-image draft",
  "status": "draft",
  "variants": [
    {
      "sku": "MY-NEW-DRAFT",
      "price": "25.00",
      "currency_code": "AUD",
      "inventory_quantity": 3
    }
  ],
  "media": [
    {
      "storage_key": "UPLOADED_KEY_1",
      "url": "UPLOADED_URL_1",
      "alt": "Front",
      "position": 0,
      "media_type": "image"
    },
    {
      "storage_key": "UPLOADED_KEY_2",
      "url": "UPLOADED_URL_2",
      "alt": "Detail",
      "position": 1,
      "media_type": "image"
    }
  ]
}
```

Save as `two-image-product.json`, run `mark8ly request POST products --file two-image-product.json`, then `mark8ly get products/RETURNED_ID`. This was verified live with the draft `cli-demo-multi-image-create`: its first creation response and readback contained two images. Reuse only authorized uploaded assets; the server validates object tenancy.

Example updates to existing records:

```sh
printf '%s' '{"status":"active"}' | mark8ly request PATCH products/PRODUCT_ID --file -
printf '%s' '{"description":"<p>Updated using the CLI.</p>","tags":["cli-demo","updated"],"seo_title":"Updated demo product"}' | mark8ly request PATCH products/PRODUCT_ID --file -
printf '%s' '{"price":"64.00","compare_at_price":"79.00","inventory_quantity":30}' | mark8ly request PATCH products/PRODUCT_ID/variants/VARIANT_ID --file -
printf '%s' '{"alt":"Backpack detail view","position":0}' | mark8ly request PATCH products/PRODUCT_ID/media/MEDIA_ID --file -
# Replace the content of an existing media row with another authorized upload.
printf '%s' '{"storage_key":"NEW_UPLOADED_KEY","url":"NEW_UPLOADED_URL","alt":"Replacement image"}' | mark8ly request PATCH products/PRODUCT_ID/media/MEDIA_ID --file -
mark8ly get products/PRODUCT_ID
```

Set all desired image positions explicitly when reordering. Uploading another image adds media; PATCH changes an existing media row's metadata or replaces its uploaded key/URL. Live replacement on the draft proof product preserved the media ID and two-image count. The image/variant IDs come from the product detail response. Plan image caps remain enforced.

The live walkthrough verified **two images on each of the three products**, alt-text changes, ordering, description/tag/SEO updates, and a variant price/stock change (backpack: AUD 59 → 64, stock 25 → 30). It also found and fixed the shared API's PostgreSQL tag-array binding bug. Empty/multiple/escaped tag arrays now have a real Postgres regression test.

## 6. Warehouse and shipping

```sh
mark8ly request POST warehouses --file cli/examples/new-demo-store/warehouse.json
mark8ly get warehouses
printf '%s' '{}' | mark8ly request PUT warehouses/WAREHOUSE_ID/default --file -
mark8ly request PATCH warehouses/WAREHOUSE_ID --file cli/examples/new-demo-store/warehouse.json
mark8ly request PUT settings/delivery/mode --file cli/examples/new-demo-store/delivery-mode.json
mark8ly request PUT settings/delivery/options --file cli/examples/new-demo-store/delivery-options.json
mark8ly request POST settings/delivery/couriers --file cli/examples/new-demo-store/courier.json
mark8ly get settings/delivery
```

The demo uses own delivery: standard AUD 7.95, express AUD 14.95, free shipping from AUD 100. Replacing options requires both `options` and `free_shipping_min`; carry existing option IDs when updating. Warehouse writes require a name, street, city, postal code, country, phone, and a region for AU. Native carrier settings also bind an explicitly verified warehouse ID.

Warehouse contact and courier tracking-template updates were applied after creation and read back. No shipping labels, real pickups or customer emails were sent.

## 7. Verify payments and shipping

Follow [Stripe onboarding for web and CLI](stripe-onboarding.md) for setup, the hidden key prompt, webhook verification and checkout troubleshooting. Do not overwrite New Demo Store’s working Stripe sandbox to repeat the test.

```sh
mark8ly get settings/supported-providers
mark8ly schema settings/payments
mark8ly get settings/payments
mark8ly get settings/shipping
```

Use the [storefront](https://new-demo-store.dev.mark8ly.com/) for purchases and the [admin order list](https://new-demo-store-admin.dev.mark8ly.com/orders) for fulfillment. The sandbox checkout for order `M-NEW-261218-00101` matched Stripe’s A$35.15 transaction, including A$7.95 manual delivery and A$3.20 tax. The order was exported to ShipStation separately. This test did not purchase postage or validate live carrier quotes.

Manual delivery is available while the demo ShipStation connection is paused. See [ShipStation V2 setup](../shipstation-v2.md) for activation. A shipping simulation never purchases postage.

## 8. Pending order and replay safety

The advanced grant allows creating a dummy order through the normal API. This fixture targets the exact demo products established above:

```sh
mark8ly schema orders
mark8ly request POST orders --file cli/examples/new-demo-store/order-draft.json
mark8ly get orders/RETURNED_ID
# Repeat with the same body and idempotency key: returns the same order.
mark8ly request POST orders --file cli/examples/new-demo-store/order-draft.json
```

The live replay returned the same order `f101189d-c529-4b1d-a120-342eedd4754d` and original timestamp, without a second order. Its status and payment remain pending; it was never confirmed, charged or fulfilled. Use fresh IDs/prices and a fresh command identity for a different intentional order. This fixture is separate from setup so rerunning store configuration does not create orders implicitly.

## 9. Export, import, watch and other APIs

```sh
mark8ly download products/export.csv --output /tmp/demo-products.csv
# Import creates new products. Prepare fresh handles/SKUs for a copy.
mark8ly import-products /tmp/new-draft-products.csv
mark8ly get csv-imports/JOB_ID
mark8ly download csv-imports/JOB_ID/errors --output /tmp/import-errors.csv
mark8ly stream dashboard/setup-progress/stream --duration 10s
mark8ly get dashboard/setup-progress
mark8ly schema orders
mark8ly schema coupons
mark8ly get subscription
mark8ly get subscription/invoices
mark8ly schema subscription/change-plan/preflight
mark8ly get 'subscription/change-plan/preflight?target_plan=studio&target_period=monthly&requested_currency=AUD'
```

CSV exports use the backend's real columns: `id,handle,title,description,status,sku,base_price,stock`. Import creates products, rather than upserting exported IDs. Importing an unchanged export back into the same store is expected to reject existing handles/SKUs; change them and use draft status to test a copy. Import job creation is not import completion: read job status and row results. Optional `--mapping FILE` supplies the canonical `column_mapping` JSON object.

The live subscription read showed `plan:trial`, `status:trialing` and an image cap of 25 per product. The explicit Studio/monthly/AUD preflight returned `allow_upgrade_now`; no plan change, card attachment or billing action was submitted. Supply the target parameters explicitly for a meaningful preview. Discovery includes direct handler query reads as well as bound query DTOs.

The shared registry covers 202 store routes, including helper-mounted registrations, plus two explicit general-store adapters. Financial actions, customer communication, deletion and other advanced operations require the advanced grant; configuration consent does not authorize them. Methods and parameters still have server-owned role/plan/state validation. WebSocket setup progress has the bounded CLI watcher as its equivalent. Workspace-wide account/team/store-creation APIs are outside a single-store grant.

Use `request ... --output NEW_PRIVATE_FILE` when a workflow deliberately needs an otherwise redacted secret-bearing response (for example, an upload preparation result); do not print it into terminal logs. For ordinary product/branding uploads use `upload`, which performs the whole transfer and attachment.

## Validation and remaining acceptance

Recorded on 2026-12-12 against the named development store:

- Real browser sign-in, encrypted loopback handoff, authoritative store verification and successful CLI reads/writes.
- Single active-session replacement; no previous-store fallback; foreign/revoked context and forged identity denial tests.
- Product/category/page creation and subsequent updates; two images per product, image ordering/alt updates, variant stock and price persistence.
- Theme, branding, S3 logo/favicon/hero, footer/pages, default warehouse, courier and own-delivery settings.
- The original replay used placeholders. Section 7 covers the separate Stripe sandbox payment and manual delivery verification.
- Private CSV export and a fresh draft import completed with `success_count:1,error_count:0`; persisted title, price, SKU and stock were read back. Existing-handle import refusals and private error CSV download were also exercised. Live setup progress watching returned the authoritative 90% snapshot.
- Desktop/mobile storefront rendering, product detail/Add to cart availability, image loading and published pages. Lazy images must be scrolled into view before asserting decoded dimensions.
- Compiled CLI help/version/schema/invalid-input smoke tests; race/vet/build/lint; generated-contract drift check; browser password/Google and none/TOTP/email challenge journeys.
- Real Postgres regression for tag-array updates, including empty, Unicode/escaped values and a foreign-tenant refusal. No shared database migration was added or run for this fix.

A dummy pending/unpaid order was created through the CLI and read back, without confirmation, payment or fulfillment. The setup checklist is **90% (9/10)**; only the custom merchant domain is unverified. A platform development domain is already working; it is not a verified custom merchant domain. Do not fabricate domain ownership or mark external provider transactions successful merely to make the checklist reach 100%.

## Failure recovery

`outcome_unknown` means the server may have committed. Read the affected resource before deciding to retry. Creation commands are not automatically retried; order/refund/import operations use their existing server idempotency contracts where available. A completed upload followed by failed attachment may leave an unattached object; inspect the product before uploading again.

`invalid_parameters` includes a safe field name when the backend provides one. Run `schema RESOURCE` for the field/type/binding rules. Upstream payloads, internal credentials and raw error messages are not echoed. A missing route may reflect a disabled server dependency; declaration coverage does not override runtime availability.

## Recorded local release checks

```sh
make cli-contract-check cli-smoke cli-check
(cd cli && GOWORK=off golangci-lint run)
(cd apps/admin && ../../node_modules/.bin/vitest run)
(cd apps/admin && ../../node_modules/.bin/tsc --noEmit)
(cd apps/admin && ../../node_modules/.bin/eslint . -c eslint.hooks.mjs --ignore-pattern '.open-next/**')
MARK8LY_CHROMIUM_PATH='/Applications/Google Chrome.app/Contents/MacOS/Google Chrome' make cli-browser-test
(cd services/marketplace-api && go test -race ./internal/handlers/admin ./internal/csvjob ./internal/product)
(cd services/marketplace-api && golangci-lint run --new-from-rev origin/main)
(cd services/marketplace-api && go vet ./internal/handlers/admin ./internal/csvjob ./internal/product && go build ./cmd/marketplace-api)
# TEST_DATABASE_URL must point to an owned disposable PostgreSQL instance.
(cd services/marketplace-api && go test -tags=integration ./internal/product -run TestUpdateBasicsPersistsPostgresTagsAndPreservesTenantScope -count=1)
MARK8LY_CHROMIUM_PATH='/Applications/Google Chrome.app/Contents/MacOS/Google Chrome' node scripts/cli-demo/verify-storefront.mjs
```

The browser executable override is local to this machine; hosted CI installs Playwright Chromium. `.open-next` is generated deployment output, excluded from source lint. The admin suite passed 194 files / 1,611 tests; source lint has 18 existing unused-directive warnings and no errors. Backend affected-package race tests passed 438 tests. Changed-line backend lint passed; an additional unfiltered run reports 110 existing findings outside this change. The tag regression first reproduced the PostgreSQL array error and then passed; the CSV download regression first reproduced HTTP 501 and then passed with cross-store refusal. No claim is made that every registered operation was executed live: destructive, real financial, external messaging and plan-gated operations remain subject to their normal requirements.

## 12. Additional store operations

The [complete operation matrix](operation-coverage.md) includes tax submission/attestation, API-key management and white-label app credentials/add-on routes mounted by registration helpers. These keep the server's plan and role gates. Use `mark8ly schema RESOURCE` before invoking a write.

```sh
mark8ly schema tax
mark8ly schema api-keys
mark8ly schema app-credentials
mark8ly schema subscription/add-on/white-label-app
mark8ly request PUT in-store/settings --file in-store-settings.json
mark8ly get in-store/catalog
mark8ly get in-store/sales
```

In-store settings were updated through the CLI with `{"in_store_enabled":true}`; catalog and sales then read successfully. Turning on the feature does not record a sale or charge a payment.

App credential endpoints use multipart bodies. Put text metadata in `fields` and local file paths in `files`, then supply the manifest via a private file or stdin:

```json
{
  "fields": { "issuer_id": "ISSUER_ID", "key_id": "KEY_ID" },
  "files": { "p8": "/private/path/key.p8" }
}
```

```sh
mark8ly request POST app-credentials/apple --multipart /private/path/apple-manifest.json
mark8ly request POST app-credentials/google --multipart /private/path/google-manifest.json
```

Google uses `files.service_account_json` and optional `fields.package_name`. Never commit manifests or credential files. These endpoints require the active Pro app add-on; dummy invalid keys do not establish provider acceptance. API-key plaintext is redacted on the terminal: explicitly use `--output NEW_PRIVATE_FILE` for its one-time response. Existing credential rotation/revocation needs the named owner's approval.

On 2026-12-12 the local 1.0.0 client passed 55 safe live read operations after enabling in-store sales. Reads needing absent owned customer/review/coupon/gift-card/campaign/segment/ticket/return/cart/member/shipment/personalisation/webhook fixtures remain unexecuted. Billing completion was deliberately excluded because that GET changes state. The WebSocket workflow uses the bounded watcher. This live sweep is separate from the full 204-operation transport/consent matrix.

Additional live CRUD checks created and updated a segment, disabled coupon with a future start date, unsent draft campaign and a draft product text personalisation field. All were read back through the CLI. The coupon status is `disabled` (not `inactive`); text personalisation fields omit `price_delta`, including zero. Nested validation errors now return a safe parameter name such as `price_delta`.

```sh
mark8ly request POST segments --file segment.json
mark8ly request PATCH segments/SEGMENT_ID --file segment-update.json
mark8ly get segments/SEGMENT_ID
mark8ly request POST coupons --file coupon.json
mark8ly request PATCH coupons/COUPON_ID --file coupon-update.json
mark8ly get coupons/COUPON_ID
mark8ly request POST campaigns --file campaign-draft.json
mark8ly request PATCH campaigns/CAMPAIGN_ID --file campaign-update.json
mark8ly get campaigns/CAMPAIGN_ID
mark8ly request POST products/DRAFT_PRODUCT_ID/personalisation-fields --file text-field.json
mark8ly request PATCH products/DRAFT_PRODUCT_ID/personalisation-fields/FIELD_ID --file text-field-update.json
mark8ly get products/DRAFT_PRODUCT_ID/personalisation-fields
```

The executed create bodies were:

```json
{
  "segment.json": {
    "name": "CLI v1 demo segment",
    "description": "Dummy development segment; no campaign sends",
    "rules": "[]"
  },
  "coupon.json": {
    "code": "CLI-V1-DEV-20261212",
    "title": "CLI v1 future demo discount",
    "type": "percentage",
    "value": "10",
    "usage_limit": 1,
    "per_customer": 1,
    "starts_at": "2099-01-01T00:00:00Z"
  },
  "campaign-draft.json": {
    "name": "CLI v1 draft only",
    "type": "email",
    "subject": "Dummy dev draft",
    "content": "CLI test, never send",
    "segment_id": "SEGMENT_ID",
    "coupon_id": "COUPON_ID",
    "show_on_storefront": false
  },
  "text-field.json": {
    "key": "cli_v1_message",
    "label": "Demo message",
    "kind": "text",
    "required": false,
    "position": 0,
    "max_length": 40
  }
}
```

Save each named object as its own file; substitute returned IDs. Updates used the corresponding schema fields: segment name/description/rules, coupon title/status=`disabled`, campaign name/content, and text label/help_text/max_length=`60`. Campaigns remained drafts and no send/schedule command ran.

## 13. Configure the shopper storefront through the CLI

`homepage-content.json` configures the hero, primary/secondary calls to action, marquee, three featured products, delivery copy and store story. Resolve `hero.aside_image_url` from `mark8ly get branding` after the hero upload. `storefront-settings.json` configures the announcement link, shopper-facing tagline, footer Shop/Our store/Helpful information navigation and default SEO description. The replay script resolves the uploaded hero as the SEO social image too.

```sh
mark8ly get general
mark8ly schema branding
mark8ly request PATCH general --file cli/examples/new-demo-store/general.json
mark8ly get branding
# Replace RESOLVE_UPLOADED_HERO_URL with the returned hero_image_url first.
mark8ly request PUT branding --file resolved-homepage-content.json
mark8ly request PUT branding --file cli/examples/new-demo-store/storefront-settings.json
# Include seo_og_image_url with the returned hero_image_url in a private JSON file.
mark8ly request PUT branding --file resolved-social-image.json
mark8ly get branding
mark8ly get pages
```

`python3 scripts/cli-demo/setup.py --apply` performs these updates through the CLI and checks persisted homepage, footer and SEO settings. The browser verifier checks the rendered hero/story, calls to action, footer navigation, social metadata, product cards/images, published pages and mobile layout. No storefront settings were changed through the browser.
