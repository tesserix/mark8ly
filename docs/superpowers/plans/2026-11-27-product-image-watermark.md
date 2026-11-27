# Product image watermarks Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A per-store "Watermark product images" setting. When it is on, every product photo the shop shows is drawn with the store's logo or name at request time, and no page, API response or cart a shop visitor can reach carries the clean original's bucket address.

**Architecture:** The settings are new columns on `store_branding`. marketplace-api works out the per-request image policy and swaps product-media URLs for an opaque same-origin route address `/media/<kind>/<id>/<version>` in every buyer-facing response. The version is a hash that only Go computes. The storefront (Next.js) serves that route: it asks a new internal marketplace-api endpoint for the media item's `storage_key` source and the store's settings, resizes the image with `sharp`, composites an SVG watermark and responds with immutable cache headers. A shared SVG builder in `packages/ui` draws both the served images and the admin live preview.

**Tech Stack:** Go (gin, gorm, Postgres migrations), Next.js 16 (apps/storefront route handler, apps/admin), sharp 0.35 (libvips + librsvg + fontconfig), vitest, Go tests (`-tags=integration` for DB).

**Spec:** `docs/superpowers/specs/2026-11-27-product-image-watermark-design.md`

## Global Constraints

- Off by default. A store with it off sees no change in its product data: same `url` values, same images. The ETag string format changes for every store (Task 5), which causes one cache revalidation.
- Setting values (DB, JSON and TS use the same literals):
  - `watermark_enabled` bool, default `false`.
  - `watermark_mark` `logo` | `name`, default `logo`. `logo` with no `logo_url` set means the shop-name mark is used, which gives "Shop logo if one is set, else Shop name".
  - `watermark_placement` `top-left` | `top-right` | `bottom-left` | `bottom-right` | `centre` | `repeated`, default `bottom-right`.
  - `watermark_opacity` integer 10–60, default `30`.
  - `watermark_size` `small` | `medium` | `large`, default `medium`. These are fractions of the image's shorter side: small `0.12`, medium `0.20`, large `0.30`. The spec does not give the numbers; these values are a decision made here.
- Route address: `/media/p/<productMediaId>/<version>` for product media and `/media/m/<personalisationFieldId>/<version>` for a personalisation mockup. Optional `?w=`. The API always emits the address without `w`.
- Widths snap to `256, 640, 1080, 1600`. Any other `w` rounds up to the next step. A missing, invalid or larger `w` gives `1600`. The long side is capped at 1600 px.
- The route draws from `storage_key` (product media) or `mockup_storage_key` (mockups). It never draws from `gcs_path_original`.
- It fails closed. When drawing or a logo load fails, the route returns an error with a short cache lifetime and never the unmarked image. A store with watermarking off gets a 404 from the route. A logo that is not set falls back to the shop-name mark.
- PNG sources stay PNG. Every other source becomes JPEG (`quality: 82`, `mozjpeg: true`). There is no WebP/AVIF negotiation.
- Only `media_type = 'image'` rows are rewritten. Video URLs are left alone (non-goal).
- Admin, the recrop tool, order fulfilment, dashboards and seller emails keep the original URLs. `order_items.image_url` always stores the original.
- Help text, verbatim: "Makes copying your photos harder. It can't stop screenshots or someone determined to remove it."
- Editing uses the existing branding gate (`authz.BrandingEditRole` on `PUT /admin/stores/:storeId/branding`, `canEditSettings` in admin). No new authz.
- The migration is `000151`. A parallel own-courier branch may also claim 151, so renumber at merge if it does.
- No `fmt.Print*` in `services/*/internal`. Commits carry no AI attribution.

## Review Focus

1. **Settings change behind a cached product API.** An `If-None-Match` from Cloudflare or Next must not get a 304 that keeps old image URLs after the owner turns watermarking on or changes it. The ETag has to change. *(Task 5 test `TestETagChangesWithWatermarkSettings`.)*
2. **Route addresses must not leak into seller-side data.** After a watermarked checkout, the admin order view and the dashboard show the original image, not a relative `/media/...` path that breaks on the admin origin. *(Task 6 test `TestCheckoutStoresOriginalImageForRouteURL`.)*
3. **Long or non-Latin shop names.** A 60-character name stays inside the image. A Hindi or Thai name renders as glyphs, not empty boxes. A name in a script we do not bundle falls back to the store slug. *(Task 8 `long name` test, Task 9 `pickMarkText` tests.)*
4. **A logo URL that is foreign, huge or SVG.** A logo off the allowlisted media hosts must not be fetched (SSRF). Anything over 2 MB fails closed. An SVG logo renders. *(Task 10 tests.)*
5. **Video rows and old order snapshots.** Video media keep their URL. An order or wishlist image whose URL no longer matches any media row (after a recrop or delete) is dropped for a watermarked store rather than shown clean. *(Task 5 `video` test, Task 6 `unmatched` test.)*

---

### Task 1: Prove sharp and the watermark fonts run in the storefront image

This task is a gate. If sharp or the fonts cannot work in the standalone runtime image, stop and re-plan with the drawing in a Go handler in marketplace-api (spec fallback). Tasks 2–7 do not depend on where the drawing happens.

**Files:**
- Modify: `apps/storefront/package.json` (add `"sharp": ">=0.35.5 <0.36"` to dependencies; storefront code imports it directly), `package-lock.json` (via `npm install sharp@">=0.35.5 <0.36" -w @mark8ly/storefront`)
- Create: `apps/storefront/assets/watermark-fonts/` holding the SemiBold TTFs of Noto Sans, Noto Sans Devanagari, Bengali, Tamil, Telugu, Kannada, Malayalam, Gujarati, Gurmukhi and Thai (Google Fonts, OFL), plus `OFL.txt` and `fonts.conf`. The `fonts.conf` lists only `<dir>/app/apps/storefront/assets/watermark-fonts</dir>` and has a cachedir under `/tmp`.
- Modify: `apps/storefront/Dockerfile`, runtime stage: `COPY --from=builder … /src/apps/storefront/assets ./apps/storefront/assets` and `ENV FONTCONFIG_FILE=/app/apps/storefront/assets/watermark-fonts/fonts.conf`
- Test: `apps/storefront/lib/watermark/sharp-runtime.test.ts`

**Interfaces:**
- Produces: `sharp` importable from storefront server code. Fonts resolvable by fontconfig as family `Noto Sans`, with per-glyph fallback across the bundled scripts.

- [ ] **Step 1: Write the failing test** `sharp renders SVG text in Latin, Devanagari and Thai`. For each of `"Sugarcoat"`, `"सुगरकोट"` and `"ชูก้าร์โค้ท"`, composite `<svg width="400" height="100"><text x="10" y="70" font-family="Noto Sans" font-size="48" fill="#000">…</text></svg>` onto a 400×100 white PNG. Assert that the count of non-white pixels is `> 500`. Assert that the Devanagari render differs from a render of `"□□□"` (tofu) with `Buffer.compare(a, b) !== 0`. Set `process.env.FONTCONFIG_FILE` to the repo `fonts.conf` in a `beforeAll`. For the local run, the test writes a temp `fonts.conf` pointing at `path.resolve(__dirname, "../../assets/watermark-fonts")`.
- [ ] **Step 2:** Run `cd apps/storefront && npx vitest run lib/watermark/sharp-runtime.test.ts`. Expected: FAIL (no sharp dep / no fonts).
- [ ] **Step 3:** Add the dependency, fonts, `fonts.conf` and Dockerfile lines above.
- [ ] **Step 4:** Run the test again. Expected: PASS.
- [ ] **Step 5: Prove it in the built image.** Run `docker build -f apps/storefront/Dockerfile -t sf-wm .` and then `docker run --rm --entrypoint node sf-wm -e "const s=require('/app/node_modules/sharp');s({text:{text:'सुगरकोट',font:'Noto Sans',dpi:200}}).png().toBuffer().then(b=>console.log('ok',b.length))"`. Expected: `ok <n>` with no "Fontconfig error" on stderr. If `/app/node_modules/sharp` is absent, standalone tracing did not include it: add `outputFileTracingIncludes: { "/media/**": ["../../node_modules/sharp/**", "../../node_modules/@img/**"] }` to `next.config.ts` and repeat. If it still fails, stop (see the gate above).
- [ ] **Step 6: Commit** `build(storefront): ship sharp and watermark fonts in the runtime image`

### Task 2: Watermark settings columns, model and validation

**Files:**
- Create: `services/marketplace-api/migrations/000151_branding_watermark.up.sql`, `.down.sql`
- Modify: `services/marketplace-api/internal/branding/models.go` (fields and enum sets), `internal/branding/service.go` (`UpdateInput`, `Update`, `defaultBranding`)
- Test: `internal/branding/watermark_test.go`, `internal/branding/repository_integration_test.go` (extend)

**Interfaces:**
- Produces columns on `store_branding`:
  - `watermark_enabled boolean NOT NULL DEFAULT false`
  - `watermark_mark varchar(10) NOT NULL DEFAULT 'logo' CHECK (watermark_mark IN ('logo','name'))`
  - `watermark_placement varchar(20) NOT NULL DEFAULT 'bottom-right' CHECK (… six values)`
  - `watermark_opacity smallint NOT NULL DEFAULT 30 CHECK (watermark_opacity BETWEEN 10 AND 60)`
  - `watermark_size varchar(10) NOT NULL DEFAULT 'medium' CHECK (… three values)`
- Go: `StoreBranding.WatermarkEnabled bool`, `WatermarkMark string`, `WatermarkPlacement string`, `WatermarkOpacity int`, `WatermarkSize string`. The gorm tags have **no `default:`**: `Upsert` uses `Select("*")` (see the `ShowPoweredBy` comment, #394), so `defaultBranding()` supplies `logo`, `bottom-right`, `30` and `medium`.
- Go: `branding.WatermarkMarks`, `WatermarkPlacements`, `WatermarkSizes map[string]bool`. `UpdateInput` gains `WatermarkEnabled *bool` and `WatermarkMark`, `WatermarkPlacement`, `WatermarkSize *string`, `WatermarkOpacity *int`.

- [ ] **Step 1: Write failing tests** in `watermark_test.go` (fake repo, as `support_email_test.go` does):
  - `TestUpdateRejectsWatermarkOpacityOutOfRange`: 9 and 61 → `apperrors` validation error on field `watermark_opacity`. 10 and 60 → OK.
  - `TestUpdateRejectsUnknownWatermarkPlacement`: `"middle"` → validation error `watermark_placement`.
  - `TestUpdateRejectsUnknownWatermarkMarkAndSize`.
  - `TestDefaultBrandingWatermarkDefaults`: `Enabled == false`, `Mark == "logo"`, `Placement == "bottom-right"`, `Opacity == 30`, `Size == "medium"`.
  - Integration `TestUpsertFirstSaveKeepsWatermarkDefaults`: the first branding save with only `Tagline` set persists opacity `30`, not `0`.
- [ ] **Step 2:** Run `cd services/marketplace-api && go test ./internal/branding/ -run Watermark`. Expected: FAIL (undefined fields).
- [ ] **Step 3:** Write the migration, fields, enum maps, the `Update` branches (validate with `apperrors.ValidationFailed(field, msg)`, the same as the colour fields) and the defaults.
- [ ] **Step 4:** Run `go test ./internal/branding/` and `TEST_DATABASE_URL=… go test -tags=integration ./internal/branding/ ./internal/tenantpurge/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(branding): store watermark settings`

### Task 3: Admin branding API carries the watermark fields

**Files:**
- Modify: `services/marketplace-api/internal/handlers/admin/branding.go` (`BrandingResponse`, `toBrandingResponse`, the update request struct, mapping to `UpdateInput`)
- Test: `internal/handlers/admin/branding_watermark_test.go`

**Interfaces:**
- Consumes: Task 2 fields.
- Produces JSON on `GET`/`PUT /admin/stores/:storeId/branding`: `watermark_enabled` (bool), `watermark_mark`, `watermark_placement`, `watermark_size` (string), `watermark_opacity` (number). The request struct uses pointer fields; nil means unchanged. The public storefront branding response (`handlers/storefront/branding.go`) does **not** get these fields.

- [ ] **Step 1: Write the failing test** `TestBrandingPutRoundTripsWatermark`. PUT `{"watermark_enabled":true,"watermark_placement":"repeated","watermark_opacity":45}`, then GET. Assert those three values plus `watermark_mark == "logo"` and `watermark_size == "medium"`. Model it on `branding_support_email_test.go`. Also assert that `TestPublicBrandingExposureIsExactlyWhatTheCommentClaims` (storefront) still passes unchanged.
- [ ] **Step 2:** Run `go test ./internal/handlers/admin/ -run Watermark`. Expected: FAIL.
- [ ] **Step 3:** Add the fields and mapping.
- [ ] **Step 4:** Run `go test ./internal/handlers/admin/ ./internal/handlers/storefront/ -run 'Watermark|Exposure'`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(admin-api): expose watermark settings on branding`

### Task 4: `watermark` package: version hash and route paths

**Files:**
- Create: `services/marketplace-api/internal/watermark/version.go`, `version_test.go`

**Interfaces:**
- Produces:
  - `const RendererVersion = "1"`. Bump it when the drawing changes, which re-addresses every image.
  - `type Settings struct{ Mark, Placement, Size string; Opacity int }` and `func SettingsFrom(b *branding.StoreBranding) Settings`.
  - `type Mark struct{ Kind, Value string }`. Kind is `logo` (Value = logo URL) or `name` (Value = store name).
  - `func EffectiveMark(b *branding.StoreBranding, storeName string) Mark`. It returns the `logo` mark only when `WatermarkMark == "logo"` and `LogoURL` is non-empty after a trim; otherwise the `name` mark.
  - `func Version(s Settings, m Mark, sourceKey string) string`
  - `func RoutePath(kind, id, version string) string` → `"/media/" + kind + "/" + id + "/" + version`. Kinds: `const KindProduct = "p"`, `KindMockup = "m"`.
  - `func ParseRoutePath(p string) (kind, id, version string, ok bool)`. `ok` requires kind ∈ {p,m}, id a UUID, and version matching `^[0-9a-f]{12}$`. A query string, if present, is ignored.
- Version algorithm (not determined by the signature):

```go
fields := []string{RendererVersion, s.Mark, s.Placement, strconv.Itoa(s.Opacity), s.Size, m.Kind, m.Value, sourceKey}
sum := sha256.Sum256([]byte(strings.Join(fields, "\n")))
return hex.EncodeToString(sum[:])[:12]
```

- [ ] **Step 1: Write failing tests**:
  - `TestVersionChangesWithEachInput`: changing any one of opacity, placement, size, mark kind, logo URL, store name or source key changes the result. Identical inputs give an identical result.
  - `TestVersionIsTwelveHex`.
  - `TestEffectiveMarkFallsBackToNameWithoutLogo`: `WatermarkMark:"logo"` with `LogoURL:nil` gives `{name, "Sugarcoat"}`. With `LogoURL:"  "` the result is also `name`.
  - `TestRoutePathRoundTrip`.
  - `TestParseRoutePathRejects`: `/media/x/<uuid>/abcdefabcdef`, `/media/p/not-a-uuid/abcdefabcdef`, `/media/p/<uuid>/ABC`, `https://storage.googleapis.com/b/k` → `ok == false`.
- [ ] **Step 2:** Run `go test ./internal/watermark/`. Expected: FAIL.
- [ ] **Step 3:** Implement the code.
- [ ] **Step 4:** Run `go test ./internal/watermark/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(watermark): version hash and route paths`

### Task 5: Storefront product API swaps image URLs for watermarked stores

**Files:**
- Create: `services/marketplace-api/internal/watermark/policy.go`, `policy_test.go`
- Modify: `internal/handlers/storefront/dto.go` (`ToStorefrontProductResponse` gets a policy parameter), `personalisation_dto.go` (`ToStorefrontPersonalisationFields` likewise), `products.go` (`WithWatermarks(db *gorm.DB)`, and the policy is loaded in `List`, `listBySlugs` and `GetByHandle`), `categories.go` (`ListByCategorySlug` and the other `setCacheHeaders` caller), `cache.go` (`buildETag`, `setCacheHeaders` and `checkIfNoneMatch` gain `tag string`), `cmd/marketplace-api/main.go:1857` (chain `.WithWatermarks(conn)`)
- Modify tests: every existing call of the three changed functions in `dto_test.go`, `personalisation_dto_test.go` and `storefront_integration_test.go` (pass `nil`)
- Test: `internal/handlers/storefront/watermark_urls_test.go`

**Interfaces:**
- Consumes: Task 4.
- Produces (`internal/watermark/policy.go`):
  - `type Policy struct{ settings Settings; mark Mark }`. A nil `*Policy` means off, and every method is nil-safe.
  - `func LoadPolicy(ctx context.Context, db *gorm.DB, store *stores.Store) (*Policy, error)` reads the branding row with `branding.NewRepository().GetByStoreID`. A missing row or `WatermarkEnabled == false` returns `nil, nil`. A DB error returns the error, and callers respond 500 (fail closed, never assume off).
  - `func (p *Policy) MediaURL(m product.Media) string`. It returns `m.URL` when `p == nil` or `m.MediaType != "image"`; otherwise `RoutePath(KindProduct, m.ID, Version(p.settings, p.mark, m.StorageKey))`.
  - `func (p *Policy) MockupURL(fieldID, storageKey, mediaBaseURL string) string`. Off: today's `base + "/" + key`. On: `RoutePath(KindMockup, fieldID, Version(…, storageKey))`.
  - `func (p *Policy) Tag() string`. Off gives `"off"`; on gives `Version(p.settings, p.mark, "")`.
  - `func (p *Policy) VersionFor(sourceKey string) string`, used by Task 7.
- Produces: `ToStorefrontProductResponse(a *product.Aggregate, categories []StorefrontCategoryRef, wm *watermark.Policy)` and `ToStorefrontPersonalisationFields(fields []product.PersonalisationField, mediaBaseURL string, wm *watermark.Policy)`. The ETag becomes `W/"<store_id>-<unix_ms>-<tag>"`. Every handler loads the policy **before** `checkIfNoneMatch`.

- [ ] **Step 1: Write failing tests**:
  - `TestProductResponseUsesRouteURLWhenWatermarked`: a media row with `URL:"https://storage.googleapis.com/b/t/h/a.jpg"` and `StorageKey:"t/h/a.jpg"` gives a `url` matching `^/media/p/<id>/[0-9a-f]{12}$`. The marshalled JSON contains neither `storage.googleapis.com` nor `t/h/a.jpg`.
  - `TestProductResponseUnchangedWhenOff`: a nil policy gives `url == m.URL`.
  - `TestVideoMediaNotRewritten`: `MediaType:"video"` keeps its URL.
  - `TestMockupURLRoutedWhenWatermarked`: the mockup URL is `/media/m/<fieldId>/…` and the JSON does not contain the mockup storage key.
  - `TestETagChangesWithWatermarkSettings`: `buildETag(store, wm, "off") != buildETag(store, wm, tagA) != buildETag(store, wm, tagB)`, where tag A and tag B differ only in opacity.
  - `TestListFailsClosedWhenPolicyUnreadable` (handler test with a db whose branding query errors): 500, and the body contains no `storage.googleapis.com`.
- [ ] **Step 2:** Run `go test ./internal/watermark/ ./internal/handlers/storefront/ -run 'Watermark|ETag|Video|Mockup|FailsClosed'`. Expected: FAIL.
- [ ] **Step 3:** Implement the policy, the parameters, the ETag tag and the wiring. Fix existing callers by passing `nil`.
- [ ] **Step 4:** Run `go build ./... && go test ./internal/handlers/storefront/ ./internal/watermark/` and `TEST_DATABASE_URL=… go test -tags=integration ./internal/handlers/storefront/ -run Storefront`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(storefront-api): serve watermark route URLs for product media`

### Task 6: Checkout, orders, receipts and wishlist never expose or store the wrong URL

**Files:**
- Create: `services/marketplace-api/internal/watermark/rewrite.go`, `rewrite_integration_test.go`
- Modify: `internal/handlers/storefront/checkout.go` (after `checkoutToServiceItems` at :216), `checkout_ext.go` (after :712), `order_detail.go` (`GetOrder`, before `mapOrderToStorefrontResponse` at :369), `receipts.go` (`ReceiptsHandler.WithWatermarks(db)`, rewrites `r.Lines[i].ImageURL` in `Get`), `wishlist.go` (`WishlistHandler.WithWatermarks(db)`, rewrites `ProductImageURL` in `List`), `cmd/marketplace-api/main.go` (wire both `WithWatermarks(conn)`)

**Interfaces:**
- Consumes: Tasks 4–5.
- Produces:
  - `func OriginalsForRoutes(ctx context.Context, db *gorm.DB, storeID string, urls []*string) error`. For each non-nil url that `ParseRoutePath` accepts with kind `p`, it replaces the value with that `product_media.url`, matched on id and joined to `products.store_id = storeID`. If no row matches, the url becomes nil. Other URLs are untouched. One query.
  - `func RewriteOriginals(ctx context.Context, db *gorm.DB, p *Policy, storeID string, urls []*string) error`. With a nil `p` it does nothing. Otherwise it runs one query, `SELECT pm.id, pm.url, pm.storage_key, pm.media_type FROM product_media pm JOIN products pr ON pr.id = pm.product_id WHERE pr.store_id = ? AND pm.url IN ?`. A matched url becomes `p.MediaURL(row)`. An **unmatched url becomes nil** (fail closed: an old snapshot of a recropped or deleted photo is still a clean file).
- Buyer emails: the `orderdoc`, `campaign` and `giftcard` templates render only the store logo, not product images, so nothing changes there. Task 13 checks this.

- [ ] **Step 1: Write failing integration tests** (`TEST_DATABASE_URL`, seeded store, product and media):
  - `TestCheckoutStoresOriginalImageForRouteURL`: an item `image_url` of `/media/p/<mediaId>/<v>` is stored on `order_items.image_url` as the media's original `url`.
  - `TestOriginalsForRoutesIgnoresOtherStoresMedia`: a route URL carrying store B's media id, sent to store A, gives nil.
  - `TestRewriteOriginalsWatermarkedStore`: the original url becomes `/media/p/…`. An `unmatched` url becomes nil. With a nil policy, both stay as they were.
  - Handler tests: `GetOrder`, receipt `Get` and wishlist `List` for a watermarked store each return bodies without `storage.googleapis.com`.
- [ ] **Step 2:** Run `TEST_DATABASE_URL=… go test -tags=integration ./internal/watermark/ ./internal/handlers/storefront/ -run 'Original|Rewrite|Watermark'`. Expected: FAIL.
- [ ] **Step 3:** Implement the code and call it at the five sites.
- [ ] **Step 4:** Run the same command. Expected: PASS. Then run `go test ./internal/handlers/storefront/`.
- [ ] **Step 5: Commit** `feat(storefront-api): keep originals in orders, watermark buyer-facing order images`

### Task 7: Internal watermark-source endpoint

**Files:**
- Create: `services/marketplace-api/internal/handlers/internalsvc/watermark_source.go`, `watermark_source_test.go`
- Modify: `cmd/marketplace-api/main.go`. Mount it next to `NewStoreActiveDomainHandler` in **both** the combined server (~:3004) and the `mode.Storefront` engine (~:3216), with `cfg.InternalAuthSecret` and `cfg.MediaPublicBaseURL`.

**Interfaces:**
- Consumes: Tasks 2, 4, 5 (`LoadPolicy`, `VersionFor`, `EffectiveMark`).
- Produces: `GET /internal/watermark-source/:slug/:kind/:id`, gated by `RequireInternalAuth(secret)`, with `Cache-Control: no-store`. It resolves the slug with the same `stores.slug` lookup that `StoreActiveDomainHandler` uses.
  - 200 body:

    ```json
    {"version":"…12 hex…","source_url":"<mediaBase>/<storage_key>","placement":"…","opacity":30,"size":"…",
     "mark_kind":"logo|name","logo_url":"…|omitted","store_name":"…","store_slug":"…"}
    ```

  - 404 when: the slug is unknown; watermarking is off; kind ∉ {p,m}; id is not a UUID; the product media is not on a product of this store, or its `media_type` ≠ `image`; or a mockup field is not in this store or has no `mockup_storage_key`.
  - `func NewWatermarkSourceHandler(db *gorm.DB, mediaBaseURL string) *WatermarkSourceHandler`, `func (h *WatermarkSourceHandler) Register(g *gin.RouterGroup, internalSecret string)`.

- [ ] **Step 1: Write failing tests** (pattern: `storefront_status_test.go` with `seedStoreFixture`):
  - `TestWatermarkSource200`: `source_url` ends with the row's `storage_key`, not `gcs_path_original`, and `version == policy.VersionFor(storage_key)`.
  - `TestWatermarkSourceOtherStoresMedia404`.
  - `TestWatermarkSourceOff404`.
  - `TestWatermarkSourceRequiresInternalAuth`: a wrong header gives 401.
  - `TestWatermarkSourceMockup200`.
  - `TestWatermarkSourceNameFallback`: mark `logo` with no logo gives `mark_kind == "name"` and no `logo_url`.
- [ ] **Step 2:** Run `TEST_DATABASE_URL=… go test -tags=integration ./internal/handlers/internalsvc/ -run WatermarkSource`. Expected: FAIL.
- [ ] **Step 3:** Implement and mount.
- [ ] **Step 4:** Run the same command, then `go test ./internal/routemanifest/ ./cmd/marketplace-api/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(internal): watermark source lookup for the storefront image route`

### Task 8: Shared SVG watermark builder (`@repo/ui/watermark`)

**Files:**
- Create: `packages/ui/src/watermark.ts`, `packages/ui/src/watermark.test.ts`
- Modify: `packages/ui/package.json` exports (`"./watermark": "./src/watermark.ts"`), `apps/admin/vitest.config.ts` (alias `@repo/ui/watermark`), `apps/storefront/vitest.config.ts` (the same alias)

**Interfaces:**
- Produces:
  - `type WatermarkPlacement = "top-left" | "top-right" | "bottom-left" | "bottom-right" | "centre" | "repeated"`
  - `type WatermarkSize = "small" | "medium" | "large"`
  - `const WATERMARK_SIZE_FRACTION: Record<WatermarkSize, number> = { small: 0.12, medium: 0.2, large: 0.3 }`
  - `type WatermarkMarkInput = { kind: "logo"; href: string } | { kind: "text"; text: string }`
  - `function buildWatermarkSvg(i: { width: number; height: number; placement: WatermarkPlacement; size: WatermarkSize; opacity: number; mark: WatermarkMarkInput }): string`
- Geometry (decided here):
  - Let `s = min(w,h)`, `box = round(s × fraction)` and `margin = round(s × 0.04)`. The root is `<svg xmlns width height viewBox="0 0 w h"><g opacity="{opacity/100}">…</g></svg>`.
  - **Logo:** `<image href x y width=box height=box preserveAspectRatio="{xMinYMin|xMaxYMin|xMinYMax|xMaxYMax|xMidYMid} meet">`, aligned to the corner. The corner x/y is `margin` or `w − margin − box` (likewise for y). Centre is `(w − box)/2`.
  - **Text:** `fontSize = min(box × 0.5, (w × 0.8) / (max(1, [...text].length) × 0.6))`, `font-family="Noto Sans"`, `font-weight="600"`, `fill="#fff"`, `stroke="#000"`, `stroke-opacity="0.5"`, `stroke-width = fontSize × 0.05`, `paint-order="stroke"`. The anchor is `start`/`end`/`middle` at `margin`, `w − margin` or `w/2`. The baseline y is `margin + fontSize × 0.8` (top), `h − margin − fontSize × 0.2` (bottom) or `h/2 + fontSize × 0.35` (centre).
  - **Repeated:** a `<pattern id="wm" patternUnits="userSpaceOnUse" patternTransform="rotate(-30)">` tile. Its width is `max(box × 2.2, textWidthEstimate + box × 0.6)` and its height is `box × 1.6`. The mark is centred in the tile, and `<rect width="100%" height="100%" fill="url(#wm)"/>` fills the image.
  - All text and `href` are XML-escaped (`& < > " '`). Numbers are rounded to whole px.

- [ ] **Step 1: Write failing tests** (run through the admin vitest):
  - `logo bottom-right medium on 1000×800`: contains `x="808" y="608" width="160" height="160"` and `preserveAspectRatio="xMaxYMax meet"`.
  - `opacity 30`: contains `opacity="0.3"`.
  - `text top-left anchors start at margin`: contains `text-anchor="start"` and `x="32"`.
  - `centre logo`: `x="420" y="320"`.
  - `repeated uses a rotated pattern`: contains `<pattern` and `rotate(-30)`.
  - `escapes text`: `Tom & Jerry's <Shop>` appears as `Tom &amp; Jerry&apos;s &lt;Shop&gt;`, and the output contains no raw `<Shop>`.
  - `long name stays inside`: for a 60-character name on 1000×800, the parsed `font-size × 60 × 0.6 ≤ 800`.
- [ ] **Step 2:** Run `cd apps/admin && npx vitest run ../../packages/ui/src/watermark.test.ts`. Expected: FAIL.
- [ ] **Step 3:** Implement the builder, the export and both aliases.
- [ ] **Step 4:** Run the same command, plus `cd packages/ui && npx tsc --noEmit`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(ui): shared watermark SVG builder`

### Task 9: Storefront renderer (sharp)

**Files:**
- Create: `apps/storefront/lib/watermark/render.ts`, `render.test.ts`

**Interfaces:**
- Consumes: `buildWatermarkSvg` (Task 8). Task 1's runtime.
- Produces:
  - `const WATERMARK_WIDTHS = [256, 640, 1080, 1600] as const`
  - `function snapWidth(w: string | null): number`
  - `function pickMarkText(storeName: string, storeSlug: string): string`. It returns the name when every character is in `\p{Script=Latin|Devanagari|Bengali|Tamil|Telugu|Kannada|Malayalam|Gujarati|Gurmukhi|Thai|Common|Inherited}`; otherwise the slug.
  - `async function prepareLogo(bytes: Buffer): Promise<Buffer>`: sharp, `resize(512, 512, { fit: "inside" })`, `.png()`. It accepts SVG, PNG and JPEG.
  - `async function renderWatermarked(src: Buffer, o: { width: number; placement; size; opacity: number; mark: { kind: "logo"; png: Buffer } | { kind: "text"; text: string } }): Promise<{ body: Buffer; contentType: "image/png" | "image/jpeg" }>`. It calls `sharp(src, { limitInputPixels: 50_000_000 }).rotate().resize({ width: w, height: w, fit: "inside", withoutEnlargement: true })`, reads the resized dimensions, and composites `buildWatermarkSvg` (a logo `href` is a `data:image/png;base64,…` URI). The output is PNG if the input format is `png`, otherwise `jpeg({ quality: 82, mozjpeg: true })`. It throws on any sharp error and has no fallback path.

- [ ] **Step 1: Write failing tests**:
  - `snapWidth`: `null`→1600, `"abc"`→1600, `"0"`→1600, `"100"`→256, `"256"`→256, `"700"`→1080, `"5000"`→1600.
  - `pickMarkText`: `"सुगरकोट"` is kept, `"ชูก้าร์โค้ท"` is kept, `"Café Noël"` is kept, `"糖衣"` gives the slug.
  - `PNG stays PNG with alpha`: a 2000×1000 transparent PNG → `contentType` is `image/png`, the metadata has `hasAlpha` true, and the width is 1600.
  - `JPEG capped and marked`: a 3000×2000 solid-grey JPEG with `width: 640` → `image/jpeg`. The output long side is 640. The bottom-right box region differs from the same region of a plain resize (mean channel delta > 2).
  - `no upscaling`: a 300×200 source with `width: 1600` stays at a 300 width.
  - `throws on garbage`: `Buffer.from("not an image")` rejects.
  - `SVG logo renders`: `prepareLogo` of a small SVG gives a PNG buffer.
- [ ] **Step 2:** Run `cd apps/storefront && npx vitest run lib/watermark/render.test.ts`. Expected: FAIL.
- [ ] **Step 3:** Implement the renderer.
- [ ] **Step 4:** Run the same command. Expected: PASS.
- [ ] **Step 5: Commit** `feat(storefront): watermark renderer`

### Task 10: Storefront image route `/media/[kind]/[id]/[version]`

**Files:**
- Create: `apps/storefront/lib/watermark/handler.ts`, `handler.test.ts`, `apps/storefront/app/media/[kind]/[id]/[version]/route.ts`

**Interfaces:**
- Consumes: Task 7's JSON (as `type WatermarkSource`), Task 9's renderer and `resolveStoreSlug(host)` from `lib/slug.ts`.
- Produces:
  - `type WatermarkDeps = { lookup(slug: string, kind: string, id: string): Promise<WatermarkSource | null>; fetchBytes(url: string, maxBytes: number): Promise<Buffer> }`. `lookup` returns null on 404 and throws on anything else.
  - `const LOGO_HOSTS = ["storage.googleapis.com", "cdn.mark8ly.com"]`. `*.storage.googleapis.com` is also allowed. `http://localhost` and `fake-gcs-server` are allowed only when `NODE_ENV !== "production"`. Only `https` in production.
  - `function isAllowedLogoUrl(u: string): boolean`
  - `async function handleWatermarkRequest(r: { host: string | null; kind: string; id: string; version: string; w: string | null }, deps: WatermarkDeps): Promise<Response>`
- The response table (the decided values):

| Case | Status | Cache-Control |
|---|---|---|
| Drawn OK | 200, `Content-Type` from render, `X-Content-Type-Options: nosniff` | `public, max-age=31536000, immutable` |
| `version` ≠ `source.version` | 302 to `/media/<kind>/<id>/<source.version>` (`?w=` kept) | `public, max-age=300` |
| lookup null (off / unknown / other store) or bad kind | 404 | `public, max-age=60` |
| lookup throws, source fetch fails, logo fetch fails or is disallowed, render throws | 503, empty body | `public, max-age=30` |

- Source fetch: `maxBytes` 25 MB, timeout 5 s. Logo fetch: 2 MB, 3 s, only when `isAllowedLogoUrl`, then `prepareLogo`. A disallowed logo is an error (fail closed), not a fallback. The `name` mark uses `pickMarkText(store_name, store_slug)`.
- `route.ts`: `export const runtime = "nodejs"`, `export const dynamic = "force-dynamic"`. `GET` reads `host` from `request.headers` and builds deps with `fetch(`${MARKETPLACE_API_URL}/internal/watermark-source/${slug}/${kind}/${id}`, { headers: { "X-Internal-Auth": MARKETPLACE_INTERNAL_AUTH_SECRET }, cache: "no-store" })`. It reads the secret the way `app/api/internal/orders/[id]/receipt/route.ts` does.

- [ ] **Step 1: Write failing tests** (fake deps; a real tiny JPEG fixture made with sharp in `beforeAll`):
  - `200 immutable on current version`: status 200, the cache header as in the table, `image/jpeg`.
  - `302 on stale version keeps w`: the `Location` is `/media/p/<id>/<current>?w=640`.
  - `404 when lookup returns null`: the body is empty, so no image bytes.
  - `503 and short cache when render throws`: the source bytes are `not an image`. The body length is 0.
  - `logo on a foreign host fails closed`: `logo_url: "http://169.254.169.254/x.png"` → 503, and `fetchBytes` is never called with that URL.
  - `logo over 2 MB fails closed`.
  - `name mark uses slug for uncovered script` (assert through a spy on the render input).
- [ ] **Step 2:** Run `cd apps/storefront && npx vitest run lib/watermark/handler.test.ts`. Expected: FAIL.
- [ ] **Step 3:** Implement `handler.ts` and the thin `route.ts`.
- [ ] **Step 4:** Run `npx vitest run lib/watermark && npx tsc --noEmit`. Expected: PASS. Run `cd services/marketplace-api && go test ./internal/routemanifest/ -run Frontend`. Expected: PASS, so the new `/internal/watermark-source` reference is mounted.
- [ ] **Step 5: Commit** `feat(storefront): watermarked product image route`

### Task 11: Image loader and absolute JSON-LD images

The Next image optimiser fetches local `src` values through a mocked request with **no headers** (`next/dist/server/image-optimizer.js` `fetchInternalImage`), so the route cannot resolve host → store behind `/_next/image`. Route addresses therefore bypass the optimiser through a custom loader. Every other image keeps the optimiser. With this in place, every `next/image` caller (gallery, cards, featured products, categories, mockup, cart, checkout, orders) works without component edits. The plain `<img>` sites (`FeaturedProductsSection`, `app/r/[token]`) get the 1600 default.

**Files:**
- Create: `apps/storefront/lib/image-loader.ts`, `image-loader.test.ts`
- Modify: `apps/storefront/next.config.ts` (`images.loader: "custom"`, `images.loaderFile: "./lib/image-loader.ts"`, keep `remotePatterns`), `apps/storefront/lib/seo.ts` (`buildProductJsonLd`)
- Test: `apps/storefront/lib/seo.test.ts` (create if absent)

**Interfaces:**
- Produces: `export default function imageLoader({ src, width, quality }: { src: string; width: number; quality?: number }): string`. When `src` starts with `/media/`, it returns `${src}?w=${width}`. Otherwise it returns `/_next/image?url=${encodeURIComponent(src)}&w=${width}&q=${quality ?? 75}`.
- `buildProductJsonLd` turns a relative media url into an absolute one with `new URL(m.url, canonicalUrl(store.slug)).toString()`.

- [ ] **Step 1: Write failing tests**:
  - The loader returns `/media/p/<id>/<v>?w=640` for a route src.
  - The loader returns `/_next/image?url=https%3A%2F%2Fstorage.googleapis.com%2Fb%2Fk.jpg&w=640&q=75` for a bucket src.
  - `buildProductJsonLd` with media url `/media/p/<id>/<v>` gives `image[0] === "https://sugarcoat.mark8ly.com/media/p/<id>/<v>"` (with `STOREFRONT_BASE_DOMAIN` unset).
- [ ] **Step 2:** Run `cd apps/storefront && npx vitest run lib/image-loader.test.ts lib/seo.test.ts`. Expected: FAIL.
- [ ] **Step 3:** Implement the loader, the config and the JSON-LD change.
- [ ] **Step 4:** Run the tests and `npx tsc --noEmit`. Expected: PASS. Then `npm run build --workspace=@mark8ly/storefront` (CI only if a worktree cannot run `next build`). Expected: the build succeeds.
- [ ] **Step 5: Commit** `feat(storefront): route watermarked images around the optimiser`

### Task 12: Admin Watermark tab with live preview

**Files:**
- Create: `apps/admin/components/settings/WatermarkTab.tsx`, `WatermarkTab.test.tsx`
- Modify: `apps/admin/lib/api/marketplace-api.ts` (`StoreBranding` gets the five `watermark_*` fields with Task 3's types), `components/settings/BrandingSettingsClient.tsx` (add `"watermark"` to `Tab`, `TABS` (`{ key: "watermark", label: "Watermark", icon: Stamp }` from lucide-react) and the `?tab=` valid list; render `<WatermarkTab form patch editable previewImageUrl />`; new prop `previewImageUrl: string | null`), `app/(admin)/settings/themes/page.tsx` (fetch `listProducts(currentStore.id, { status: "active", pageSize: 1 }, session).catch(() => null)` and pass `data[0]?.media[0]?.url ?? null`)

**Interfaces:**
- Consumes: `buildWatermarkSvg`, `WatermarkPlacement`, `WatermarkSize` (Task 8), and `ToggleSwitch`, `SectionHeader`, `FieldLabel` from `BrandingSettingsClient`.
- Produces: `function WatermarkTab(p: { form: StoreBranding; patch: (u: Partial<StoreBranding>) => void; editable: boolean; previewImageUrl: string | null }): JSX.Element`. Saving goes through the existing diff-based `handleSave` with no new action.
- Copy:
  - Toggle label: "Watermark product images"
  - Help text: as in Global Constraints
  - Mark options: "Shop logo" / "Shop name"
  - Placements: "Top left", "Top right", "Bottom left", "Bottom right", "Centre", "Repeated"
  - Size: "Small" / "Medium" / "Large"
  - Opacity: a range from 10 to 60, step 5, labelled with "{n}%"
  - Hint when there is no logo: "Add a shop logo on the Identity tab to use it here."
- Preview: the `previewImageUrl` `<img>` (or a 4:3 `bg-neutral-200` box when null). On top of it sits `buildWatermarkSvg` sized to the image's natural size (captured in `onLoad`; 800×600 for the box), rendered with `dangerouslySetInnerHTML` (the builder escapes its input). The effective mark is `logo` only when `watermark_mark === "logo"` and `logo_url` is set; otherwise `text` with the store name, mirroring `EffectiveMark`. Every control is disabled when `!editable`.

- [ ] **Step 1: Write failing tests**:
  - `shows the help text verbatim`.
  - `Shop logo is disabled with hint when no logo`: the radio is `disabled` and the hint text is present.
  - `changing opacity patches watermark_opacity`: firing change to `40` calls `patch({ watermark_opacity: 40 })`.
  - `preview reflects settings`: with `watermark_opacity: 30`, the container's SVG has `opacity="0.3"`. Switching to `repeated` re-renders it with a `<pattern`.
  - `read-only when not editable`: every input is disabled.
- [ ] **Step 2:** Run `cd apps/admin && npx vitest run components/settings/WatermarkTab.test.tsx`. Expected: FAIL.
- [ ] **Step 3:** Implement the tab and its wiring.
- [ ] **Step 4:** Run the same command, plus `npx tsc --noEmit` in `apps/admin`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(admin): watermark settings with live preview`

### Task 13: Verify at the far end (UAT)

No code. This task is the proof that the deployed system emits what the tests claim.

- [ ] **Step 1:** Deploy to UAT. On a UAT store, turn watermarking on with `repeated` and 40 %.
- [ ] **Step 2:** Fetch the product page with a cache-buster: `curl -s "https://<store>.<uat-domain>/products/<handle>?cb=$RANDOM" | grep -c "storage.googleapis.com"`. Expected: `0`. Also fetch `/api/v1/storefront/stores/<slug>/products/<handle>` through the storefront key. Expected: no bucket host, no `storage_key`.
- [ ] **Step 3:** `curl -sI "https://<store>…/media/p/<id>/<v>?w=640"` should show 200, `image/jpeg`, and the immutable header. Open it and check that the mark is visible. Request it with a wrong version: expect a 302. Request a media id from another store: expect a 404.
- [ ] **Step 4:** Add the product to the cart, check out a test order, and open the order in admin. The thumbnail must be the clean original. The buyer order page must show the watermarked image. Check that the receipt email template still shows only the store logo.
- [ ] **Step 5:** Change opacity to 20. Within about 60 s, the product page references a new version, and the old version URL redirects to it.
- [ ] **Step 6:** Turn it off and note how long cached pages show empty tiles (see the plan's open point). Record the results in the PR description.

---

## Self-review notes

- **Spec coverage:**
  - setting and defaults → T2, T3, T12
  - route → T7, T9, T10
  - version → T4
  - off = unchanged → T5 nil policy
  - API substitution → T5, T6
  - JSON-LD → T11
  - cart (from API `media[0].url`) → T5
  - MockupPreview → T5 mockup, T10 kind `m`
  - buyer emails → T6 note, T13
  - admin and recrop keep originals → T6 checkout normalisation; admin handlers untouched
  - fail closed → T5, T10
  - PNG → T9
  - fonts → T1, T9
  - 1600 cap and width snapping → T9
  - tenant check → T6, T7
- **Open points carried to the user:**
  - Product pages set no Open Graph image today, so there is nothing to switch. Store-level OG is branding, which is out of scope.
  - A spec "off → 404" leaves route URLs in still-cached pages blank until those pages revalidate.
