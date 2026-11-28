# Product image watermarks

Status: design, awaiting the user's approval. Date: 2026-11-27.

## Why

Souri (Sugarcoat, laptop skins) reported that anyone can download his product photos at full quality and print them. For a seller whose product *is* the design, every shop photo is a free print file.

Today a product page hands the browser the original upload's public address (`https://storage.googleapis.com/<bucket>/<tenant>/<hash>/<file>`): in the gallery `<img>` sources, the Next image optimiser's `url=` parameter, and the Product JSON-LD (`apps/storefront/lib/seo.ts`, `buildProductJsonLd`). Right-click → Save, or the page source, gets the clean original.

## What we're building

A per-store setting, **Watermark product images**, that the owner (or an admin with store-settings rights) turns on and styles. When it's on, every product photo the shop shows has the watermark drawn into the image itself, and shop pages never contain the clean original's address.

## Goals

- The owner picks the mark: **shop logo** or **shop name** (text).
- The owner picks the placement: one of the four **corners** or **centre**, or **repeated** (tiled across the whole image).
- The owner can adjust **opacity** and **size**, with a live preview in admin before saving.
- Changing or turning off the setting shows in the shop without re-uploading anything.
- The watermark is in the image file the browser receives, not an overlay drawn on top.
- No clean original address appears anywhere a shop visitor can see it: page HTML, JSON-LD, Open Graph tags, the storefront API responses the browser can call, cart data, or buyer emails.

## Non-goals

- **DRM or anything "foolproof".** Screenshots and watermark-removal tools exist. This is a deterrent, and the setting's help text says so plainly. (The user ruled DRM out for now, 27 Nov.)
- **Stored watermarked copies.** No second file per image is kept. The watermark is drawn when an image is requested and the result is cached at the CDN (user decision, 27 Nov).
- **Stamping the watermark onto the uploaded file.** That would destroy the seller's clean original and lock the mark in place.
- Watermarking store branding (logo, banners, homepage image sections) or anything other than product media.
- Watermarking video.
- Making the media bucket private. See "Later" below.

## Anti-goals (a failure even if it works)

- A seller turns it on and the clean original is still one "view source" away.
- The seller's own admin, crop tool, or order fulfilment starts showing watermarked images.
- Buyers' personalisation preview (`MockupPreview`) or cart shows the clean original.
- Shop pages get noticeably slower, or image requests hit the database on every view.

## The setting (admin)

Lives with the store's look settings (where branding is edited today). Off by default.

| Field | Values | Default |
|---|---|---|
| Enabled | on / off | off |
| Mark | Shop logo / Shop name | Shop logo if one is set, else Shop name |
| Placement | Top left, Top right, Bottom left, Bottom right, Centre, Repeated | Bottom right |
| Opacity | 10–60 % | 30 % |
| Size | Small / Medium / Large (fraction of the image's shorter side) | Medium |

- "Shop logo" is disabled with a hint when the store has no logo.
- Preview: the store's first product photo (or a sample) rendered through the same drawing code, updating as fields change.
- Help text: "Makes copying your photos harder. It can't stop screenshots or someone determined to remove it."
- Only roles that can edit store settings (owner, manager, tenant admin) can change it.

## How it works

1. **Settings** are stored per store alongside branding. The shop name and logo come from the existing branding record, so a rename or new logo flows through.
2. **Watermarked image route.** Shop pages reference product images by an opaque address, e.g. `/media/p/<mediaId>/<version>?w=<width>`, never by the bucket address. The route:
   - looks up the media item's original (server side only) and the store's watermark settings;
   - resizes to the requested width, capped at **1600 px** on the long side;
   - draws the watermark per the settings;
   - responds with long-lived cache headers so the CDN serves repeats.
   `<version>` is a short hash of (watermark settings + logo/name + the media item's current storage key), so any change produces new addresses and the CDN never serves a stale mark.
3. **When the setting is off,** shop pages keep using today's addresses. No behaviour change for stores that don't opt in.
4. **When it's on, everything the shop exposes switches to the route:** product gallery and thumbnails, product cards and grids (`ProductCardMedia`, `FeaturedProducts`, `FeaturedProductsSection`, category grids), cart `imageUrl`, Product JSON-LD, Open Graph images for product pages, personalisation `MockupPreview` base image, and product images in buyer emails. The storefront API responses the browser can reach must not include the original address either; the address substitution happens in the API, not only in the storefront.
   The storefront product API builds media in one place: `StorefrontMediaResponse` in `services/marketplace-api/internal/handlers/storefront/dto.go` (mapper around line 174). It already omits `storage_key` and `gcs_path_original`; for a watermarked store its `url` becomes the route address. Every other public handler or email that emits a product image URL must go through the same substitution. The builder lists them in the plan; cart, orders, search and buyer emails are the known ones.
5. **Admin and internal uses keep the original:** admin product editor, recrop (`service_media_recrop.go` reads `gcs_path_original`), order fulfilment and seller emails.

## Constraints

- Storage keys are content-addressed (`media.BuildStorageKey`: tenant/hash/filename), so a clean original can't be guessed without having the file. That's what makes "never publish the address" meaningful while the bucket stays public.
- Product media can be PNG with transparency (#1162). The route keeps PNG as PNG; others go to JPEG or WebP.
- The CSP `img-src` currently allows `storage.googleapis.com`; the new route is same-origin, so it needs no change.
- Recrop writes a new file and updates the storage key; `<version>` must include the key so the shop picks it up.

## Route rules

- **Source file:** the route draws from the media item's current `storage_key`, the cropped shop copy that `url` points at today, **not** `gcs_path_original`. `gcs_path_original` is the uncropped upload that only recrop reads. This keeps crops showing in the shop, and recrops change the version.
- **Widths:** snapped to a fixed list (e.g. 256, 640, 1080, 1600). Any other `w` rounds up to the next step, capped at 1600. This bounds CPU and cache variants.
- **Tenant check:** the media item must belong to the store serving the request (host → store). Otherwise 404.
- **Version check:** only the current `<version>` is drawn. A stale version gets a redirect to the current address. A store with watermarking off gets a 404 from the route, so it can never return a clean image.
- **Fails closed:** if drawing fails (image library error, logo can't be loaded), the route returns an error with a short cache lifetime, never the unmarked image. The shop shows its normal empty-image state for that tile. A missing logo falls back to the shop-name mark rather than failing.
- **Text in any script:** the shop-name mark uses a font with broad script coverage (e.g. Noto Sans plus the scripts our signup countries use) so non-Latin names render, not empty boxes.

## Decided by me (check these)

- **Fail closed** on drawing errors (above): a briefly blank tile beats leaking the clean file.

- **Where the drawing happens:** a storefront route handler (Next.js) using `sharp`, calling marketplace-api server-side for the media item's storage key and the store's settings (a small internal endpoint, added if none exists). `sharp` is in the root `package.json`, not `apps/storefront/package.json`, and the storefront builds `output: "standalone"`; the plan's first task proves sharp ships in the storefront image (add it to the storefront's own dependencies if not). If it can't, draw in a Go handler in marketplace-api instead.
- **1600 px cap** on watermarked images: enough for zoom on a laptop screen, too small for a good print of a skin.
- **Defaults** in the table above.
- **Text watermark font:** the store's heading font if it's a bundled font, otherwise a neutral sans.

## Left to the builder

- Exact storage of the settings (columns on the branding row vs a small table).
- Cache header values and whether to add WebP/AVIF negotiation.
- Admin layout of the preview.
- Test approach (a unit test for the drawing and the version hash, an integration test that a watermarked store's product page and storefront API contain no bucket address).

## Later (not in this work)

- Make the media bucket private and serve originals to admin via signed URLs, so even a leaked address stops working.
- Watermarks on store branding images or video.
- A "download protection" pass for digital products, if sellers start selling files.
