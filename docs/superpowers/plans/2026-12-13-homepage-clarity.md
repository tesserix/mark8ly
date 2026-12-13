# Homepage Clarity Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Cut the mark8ly.com homepage from ten sections to six, put the video in the hero behind a poster that shows the product, and prepare and swap in a shorter video.

**Architecture:** All page changes are in one server component, `apps/onboarding/app/page.tsx`, which must stay statically prerendered. Tests are source scans run by Playwright's runner in plain Node (the pattern in `tests/unit/homepage-static-render.spec.ts`), plus one browser spec. The video is assembled with ffmpeg from two generated clips and four screen recordings the owner supplies.

**Tech Stack:** Next.js 16 App Router, Tailwind, `@playwright/test` (unit and e2e), ffmpeg.

**Spec:** `docs/superpowers/specs/2026-12-13-homepage-clarity-design.md`

## Global Constraints

- Work on a new branch `feat/homepage-clarity`, not `main`.
- Commit messages and PR text carry no AI attribution of any kind.
- `/` stays statically prerendered: no `cookies()`, `headers()`, `searchParams`, `export const dynamic` in `app/page.tsx`.
- `HERO.title`, `HERO.subtitle`, `HERO.terms`, `HOME_TITLE`, `HOME_DESCRIPTION` in `lib/copy/home.ts` are not changed.
- The video never autoplays. `controls`, `playsInline`, `preload="metadata"` stay.
- No generated footage of screens, interface, text or logos. Flow is used for the two human shots only.
- The words "Bondi" and the demo store's beach hero do not appear in the hero, the poster or the new video.
- Video file at or under 6 MB.
- All paths below are relative to the repo root. Run app commands from `apps/onboarding`.

## Review Focus

Each line is pinned by a test in the task named.

1. **Phone-width visitor.** At 390×844 the "Start free" button is visible without scrolling and sits above the video. (Task 2, e2e)
2. **Visitor who never presses play.** The poster shows a product for sale, not a storefront homepage, the label says it is a video, and the video has not been downloaded (`preload="metadata"`). (Task 2, unit)
3. **Visitor using the header or footer nav.** Neither links to `/#features` or `/#compare`, anchors that no longer exist. (Task 1, unit)
4. **Search engine reading the structured data.** Every image and video path named in `app/page.tsx` exists under `public/`. (Task 1, unit)
5. **Visitor with sound off.** Captions show without the visitor turning them on. (Task 4, unit)

## Deviation from the spec

The spec asks for captions burned into the video. The ffmpeg on this machine has no `subtitles` or `drawtext` filter and no ImageMagick is installed. This plan shows captions with a `<track default>` instead, and puts the poster label ("▶ Watch how it works") on the page as a `<figcaption>`, not in the image. Same result for the visitor, no new tooling.

## Changes made while building (Tasks 1 and 2)

- The poster is the 20s frame cropped to the product (`crop=1440:810:240:110`), because the full frame was too small to read in the desktop hero.
- "▶ Watch how it works · 1 min" is a caption under the video, not an overlay. Over the poster it covered the product name, and the browser's control bar already shows a play button.
- `app/sitemap.ts` moves the homepage's date forward with each change to `app/page.tsx`; Task 4 must do the same.
- `tests/e2e/testimonials.spec.ts` now expects Pricing to follow the testimonials.
- `npm run lint` fails on the local `.open-next/` build folder regardless of this work; lint the source folders: `npx eslint app components tests lib -c eslint.hooks.mjs`.

## File Structure

| File | Change | Responsibility |
| --- | --- | --- |
| `apps/onboarding/app/page.tsx` | modify | Section order, hero, how-it-works copy, JSON-LD |
| `apps/onboarding/components/marketing/Comparison.tsx` | delete | Only used by the homepage |
| `apps/onboarding/components/marketing/Header.tsx`, `Footer.tsx` | modify | Nav anchor |
| `apps/onboarding/tests/unit/homepage-sections.spec.ts` | create | Source-scan tests for this plan |
| `apps/onboarding/tests/unit/homepage-static-render.spec.ts` | modify | Drop the deleted island |
| `apps/onboarding/tests/e2e/homepage-hero.spec.ts` | create | Phone-width hero check |
| `apps/onboarding/public/screens/{storefront.png,checkout.png,admin-orders.jpg,storefront-product.jpg}` | delete | No longer shown |
| `apps/onboarding/public/video/*` | replace | Poster in Task 2; all files in Task 4 |
| `docs/marketing/HOMEPAGE-VIDEO-SHOTLIST.md` | create | What the owner records and generates |

---

### Task 1: Six sections

**Files:**
- Modify: `apps/onboarding/app/page.tsx`
- Modify: `apps/onboarding/components/marketing/Header.tsx:12-14`, `Footer.tsx:46`
- Delete: `apps/onboarding/components/marketing/Comparison.tsx`
- Modify: `apps/onboarding/tests/unit/homepage-static-render.spec.ts:75-78`
- Create: `apps/onboarding/tests/unit/homepage-sections.spec.ts`

**Interfaces:**
- Produces: `<section id="how-it-works">` on the homepage; `tests/unit/homepage-sections.spec.ts` with helpers `read(rel)` and `codeOnly(source)` copied from `homepage-static-render.spec.ts`, which Tasks 2 and 4 add tests to.

- [ ] **Step 1: Write the failing tests** in `tests/unit/homepage-sections.spec.ts`

```ts
const HOMEPAGE = "apps/onboarding/app/page.tsx";

test("main renders the six sections in order", () => {
  const src = codeOnly(read(HOMEPAGE));
  const main = src.slice(src.indexOf('<main id="main">'), src.indexOf("</main>"));
  const tags = [...main.matchAll(/<([A-Z]\w+)/g)].map((m) => m[1]);
  expect(tags).toEqual([
    "Hero", "HowItWorks", "Testimonials", "Pricing", "Faq", "FinalCta",
  ]);
});

test("removed sections leave no code behind", () => {
  const src = codeOnly(read(HOMEPAGE));
  for (const name of ["Tour", "Features", "FeaturePlate", "FEATURES", "Manifesto", "Comparison"]) {
    expect(src, name).not.toMatch(new RegExp(`\\b${name}\\b`));
  }
});

test("nav links point at an anchor the homepage has", () => {
  expect(codeOnly(read(HOMEPAGE))).toContain('id="how-it-works"');
  for (const rel of [
    "apps/onboarding/components/marketing/Header.tsx",
    "apps/onboarding/components/marketing/Footer.tsx",
  ]) {
    const src = read(rel);
    expect(src, rel).not.toContain("/#features");
    expect(src, rel).not.toContain("/#compare");
    expect(src, rel).toContain('{ href: "/#how-it-works", label: "How it works" }');
  }
});

test("every public asset the homepage names exists", () => {
  const src = codeOnly(read(HOMEPAGE));
  const paths = [...src.matchAll(/["'`}](\/(?:video|screens|steps)\/[\w.-]+)/g)].map((m) => m[1]);
  expect(paths.length).toBeGreaterThan(0);
  for (const p of paths) {
    expect(existsSync(path.join(REPO_ROOT, "apps/onboarding/public", p)), p).toBe(true);
  }
});
```

- [ ] **Step 2: Run and see them fail**

Run: `npm test -- homepage-sections`
Expected: the first three fail; the asset test passes.

- [ ] **Step 3: Change `app/page.tsx`**

- `<main>` children become `<Hero />`, `<HowItWorks />`, `<Testimonials />`, `<Pricing catalogue={SHARED_PRICING_CATALOGUE} />`, `<Faq />`, `<FinalCta />`.
- Delete the functions `Tour`, `Manifesto`, `Features`, `FeaturePlate`, the `FeaturePlateProps` interface, the `FEATURES` array, their comment banners, and the `Comparison` import. The manifesto's three points are already on `/about` (`app/about/page.tsx:230-240`).
- In `buildHomeJsonLd`, delete the `screenshot:` line (line 197). The feature screenshots are no longer on the page, and the step photos are illustrations, not screenshots.
- The `VideoObject` entry stays as it is in this task.
- Add `id="how-it-works"` to the `HowItWorks` `<section>`.
- Update the file's header comment: the client islands are now the FAQ accordion and Pricing.

The video is off the page between this task and Task 2. Do not deploy between them.

- [ ] **Step 4: Change the nav**

In `Header.tsx:12` and `Footer.tsx:46`, replace `{ href: "/#features", label: "Features" }` with `{ href: "/#how-it-works", label: "How it works" }`.

In `Header.tsx:14`, delete the `{ href: "/#compare", label: "Compare" }` item. The section it pointed at is gone, and the footer already links to the comparison pages.

- [ ] **Step 5: Delete what nothing uses**

```bash
git rm apps/onboarding/components/marketing/Comparison.tsx \
  apps/onboarding/public/screens/storefront.png \
  apps/onboarding/public/screens/checkout.png \
  apps/onboarding/public/screens/admin-orders.jpg
```

`ComparisonTable.tsx` stays; four other pages use it. `storefront-product.jpg` stays until Task 2. In `homepage-static-render.spec.ts`, remove the `Comparison.tsx` entry from `islands` and change the comment "These two" to "This one".

- [ ] **Step 6: Run everything**

Run: `npm test && npm run check-types && npm run lint`
Expected: all pass. If `sitemap-freshness.spec.ts` or a header/footer spec fails, it is pinning the old nav label or the homepage's last-modified commit; update the pin as that test's own comment instructs.

- [ ] **Step 7: Confirm the page is still static**

Run: `npm run build`
Expected: the route table lists `/` as `○ (Static)`.

- [ ] **Step 8: Commit**

```bash
git add -A apps/onboarding
git commit -m "feat(onboarding): cut the homepage to six sections"
```

---

### Task 2: Video in the hero

**Files:**
- Modify: `apps/onboarding/app/page.tsx` (`Hero`, `HowItWorks`)
- Replace: `apps/onboarding/public/video/tour-poster.jpg`
- Delete: `apps/onboarding/public/screens/storefront-product.jpg`
- Modify: `apps/onboarding/tests/unit/homepage-sections.spec.ts`
- Create: `apps/onboarding/tests/e2e/homepage-hero.spec.ts`

**Interfaces:**
- Consumes: `read`, `codeOnly`, `HOMEPAGE` from Task 1's spec file.
- Produces: the hero `<video>` with `<source src="/video/tour.mp4">`, `poster="/video/tour-poster.jpg"`, `<track src="/video/tour.en.vtt">`, and a `<figcaption>` holding the label text. Task 4 replaces the files and edits the label and attributes.

- [ ] **Step 1: Write the failing unit tests** (append to `homepage-sections.spec.ts`)

```ts
test("the hero carries the video and never the demo store", () => {
  const src = codeOnly(read(HOMEPAGE));
  const hero = src.slice(src.indexOf("function Hero()"), src.indexOf("function HowItWorks()"));
  expect(hero).toContain('<source src="/video/tour.mp4" type="video/mp4" />');
  expect(hero).toContain('poster="/video/tour-poster.jpg"');
  expect(hero).toContain('preload="metadata"');
  expect(hero).toContain("controls");
  expect(hero).not.toMatch(/\bautoPlay\b/);
  expect(hero).not.toMatch(/bondi/i);
  expect(hero).not.toContain("<Image");
  expect(hero).toContain("See an example shop");
  expect(hero).toContain('<p className="mt-5 text-base text-foreground">{HERO.terms}</p>');
  expect(hero).toContain("▶ Watch how it works · 1 min");
});

test("each how-it-works step is one short line", () => {
  const src = codeOnly(read(HOMEPAGE));
  expect(src).toContain('body: "Photos, prices and stock."');
  expect(src).toContain('body: "Send customers your shop link."');
  expect(src).toContain('body: "Orders land in your dashboard, paid and ready to pack."');
  expect(src).not.toContain("Connect your payment provider");
});
```

`Hero` must be defined before `HowItWorks` in the file for the slice to work; move `HowItWorks` directly below `Hero` to match the page order.

- [ ] **Step 2: Write the e2e test** `tests/e2e/homepage-hero.spec.ts`

```ts
test("on a phone, Start free is on the first screen and above the video", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/");
  const cta = page.getByRole("link", { name: "Start free" }).first();
  const video = page.locator("main video");
  await expect(cta).toBeInViewport();
  await expect(video).toHaveCount(1);
  const ctaBox = await cta.boundingBox();
  const videoBox = await video.boundingBox();
  expect(ctaBox!.y).toBeLessThan(videoBox!.y);
  await expect(video).toHaveJSProperty("paused", true);
});

test("on a phone, the three steps fit on one screen", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/");
  const steps = page.locator("#how-it-works ol > li");
  await expect(steps).toHaveCount(3);
  const first = await steps.first().boundingBox();
  const last = await steps.last().boundingBox();
  expect(last!.y + last!.height - first!.y).toBeLessThanOrEqual(700);
});
```

- [ ] **Step 3: Run and see the unit tests fail**

Run: `npm test -- homepage-sections`
Expected: the two new tests fail.

- [ ] **Step 4: Cut the interim poster** from the existing video's product-page scene

```bash
cd apps/onboarding
ffmpeg -y -ss 20 -i public/video/tour.mp4 -frames:v 1 -q:v 3 public/video/tour-poster.jpg
```

Open the file and confirm it shows the mug photo, "Sandstone Ceramic Mug", the price, and the caption "It's live on your store", with no shop name and no beach. The "New product" form at 9s was tried and rejected: at phone width it is a pale, empty-looking rectangle.

- [ ] **Step 5: Change `Hero`**

Replace the `<figure>` holding the `Image` with a figure of class `relative aspect-video overflow-hidden rounded-lg bg-paper-100 ring-1 ring-border-subtle` containing:

- the `<video>` element exactly as the deleted `Tour` had it (`controls`, `playsInline`, `preload="metadata"`, poster, `className="absolute inset-0 h-full w-full object-cover"`, the `<source>`, the captions `<track>`), with `aria-label="How Mark8ly works: adding a product, the product page, checkout, then the order in the admin"`;
- a `<figcaption>` with the classes the old "Demo store" figcaption used plus `pointer-events-none`, reading `▶ Watch how it works · 1 min`. Desktop browsers show no play button over a poster, so this label is what says "this is a video".

Change the second button's text from "See a demo shop" to "See an example shop". Make the terms line under the buttons easier to see: its classes change from `mt-6 text-sm text-foreground-tertiary` to `mt-5 text-base text-foreground`. The text itself (`HERO.terms`) is unchanged. Remove the now-unused `Image` import only if `HowItWorks` no longer needs it (it does; keep it). Update the Hero comment banner: the first screen now carries the film, not a storefront shot.

Grid order is already text then figure, so a phone shows headline, buttons, video.

- [ ] **Step 6: Change `HowItWorks`**

Step bodies become the three strings in the Step 1 test.

Below the `sm` breakpoint each step is a row: the photo as a 96px square on the left, and the number, title and body on the right, so all three steps fit on one phone screen. Today each step is a full-width 4:3 photo with text under it, which is about three screens of scrolling for three lines. From `sm` up the layout is unchanged.

- [ ] **Step 7: Delete the old hero picture**

```bash
git rm apps/onboarding/public/screens/storefront-product.jpg
```

- [ ] **Step 8: Run everything**

Run: `npm test && npm run check-types && npm run lint && npm run build`
Expected: all pass; `/` is `○ (Static)`.

Run, if the local stack from `SETUP_LOCAL.md` is up: `npm run test:e2e -- homepage-hero testimonials`
Expected: both pass. If the stack is not up, say so in the hand-off; do not mark this step done.

- [ ] **Step 9: Look at it**

Run `npm run dev`, open `http://localhost:4201` at 390px and 1280px wide. Confirm: headline, buttons, then video; poster shows the mug product page; the label reads as a play prompt; all three steps fit on one phone screen; pressing play works; captions can be turned on.

- [ ] **Step 10: Commit**

```bash
git add -A apps/onboarding
git commit -m "feat(onboarding): put the product film in the hero"
```

Tasks 1 and 2 can ship now. Tasks 3 and 4 follow when the footage exists.

---

### Task 3: Shot list for the new video

**Files:**
- Create: `docs/marketing/HOMEPAGE-VIDEO-SHOTLIST.md`

**Interfaces:**
- Produces: six clip file names that Task 4 consumes.

- [ ] **Step 1: Write the document.** It is addressed to the owner, in plain words, and contains exactly this:

**What to hand over:** six files in one folder, named as below, each 1920×1080, no sound needed.

| File | Length | What it shows | How |
| --- | --- | --- | --- |
| `1-maker.mp4` | 4s | A maker at a workbench with their products, phone in hand | Flow |
| `2-add-product.mp4` | 8s | Adding a product: photo, name, price | Screen recording |
| `3-publish.mp4` | 5s | Pressing "Create and publish", then the product page on the shop | Screen recording |
| `4-share.mp4` | 5s | A person sending a link from their phone | Flow |
| `5-order.mp4` | 8s | A customer paying at checkout, then the order in the admin | Screen recording |
| `6-end.mp4` | 6s | The end card | Cut from the current video (Task 4 does this) |

**Flow prompt, shot 1:** "A potter in her thirties in a small home studio in Jaipur, morning light from a window, standing at a wooden workbench with a row of finished ceramic mugs, looking at a phone in her hand and smiling slightly. Static camera, shallow depth of field, warm neutral colours, calm and unhurried. No text, no logos, no screens visible. 16:9."

**Flow prompt, shot 2:** "A man in his thirties at an outdoor cafe table in Sydney, a small parcel beside his coffee, tapping send on his phone. The phone screen faces away from the camera. Static camera, soft daylight, warm neutral colours, calm and unhurried. No text, no logos, no screens visible. 16:9."

**Rules for the screen recordings:**

- Record on the demo store's admin and shop, signed in as usual.
- Zoom the browser to 150% so the words are readable on a phone.
- One action per recording. Move the mouse slowly. No typing mistakes left in.
- For shots 3 and 5, stay on a product page and the checkout. Do not show the shop's home page or its name banner.
- Customer names and emails on the order screen must be example.com placeholders, as in the current video.

**If Flow puts text, a logo or a readable screen in a shot,** regenerate it. Those are the three things the video must not invent.

- [ ] **Step 2: Commit**

```bash
git add docs/marketing/HOMEPAGE-VIDEO-SHOTLIST.md
git commit -m "docs(marketing): shot list for the homepage film"
```

---

### Task 4: Cut and swap the video

Blocked until the owner supplies clips 1 to 5 from Task 3 in a folder outside the repo, called `$SRC` below.

**Files:**
- Replace: `apps/onboarding/public/video/tour.mp4`, `tour-poster.jpg`, `tour.en.vtt`
- Modify: `apps/onboarding/app/page.tsx` (hero figcaption, `<track>`, `VideoObject`)
- Modify: `apps/onboarding/tests/unit/homepage-sections.spec.ts`

**Interfaces:**
- Consumes: the hero `<video>` markup from Task 2; clip names from Task 3.

- [ ] **Step 1: Write the failing tests** (append to `homepage-sections.spec.ts`)

```ts
test("captions show without being turned on", () => {
  const hero = codeOnly(read(HOMEPAGE));
  expect(hero).toMatch(/<track[^>]*\bdefault\b[^>]*src="\/video\/tour\.en\.vtt"|<track[^>]*src="\/video\/tour\.en\.vtt"[^>]*\bdefault\b/s);
});

test("the structured data describes the new film", () => {
  const src = codeOnly(read(HOMEPAGE));
  expect(src).toContain('name: "How Mark8ly works"');
  expect(src).toContain('duration: "PT36S"');
  expect(src).not.toContain('duration: "PT1M"');
  expect(src).toContain("▶ Watch how it works · 36 sec");
});

test("the film stays small and the captions never name the demo store", () => {
  const dir = path.join(REPO_ROOT, "apps/onboarding/public/video");
  expect(statSync(path.join(dir, "tour.mp4")).size).toBeLessThanOrEqual(6 * 1024 * 1024);
  expect(readFileSync(path.join(dir, "tour.en.vtt"), "utf8")).not.toMatch(/bondi|demo/i);
});
```

- [ ] **Step 2: Run and see the first two fail**

Run: `npm test -- homepage-sections`

- [ ] **Step 3: Check the supplied clips.** Watch each one. Reject and report back, without cutting, if any Flow shot contains text, a logo or a readable screen, or any recording shows the shop's name banner, its home page, or a real customer's name or email.

- [ ] **Step 4: Cut the end card** from the current video, before overwriting it

```bash
ffmpeg -y -ss 53 -i apps/onboarding/public/video/tour.mp4 -t 6 -an "$SRC/6-end.mp4"
```

- [ ] **Step 5: Assemble** to 36 seconds, 1920×1080, 30fps, H.264, no audio track

Trim each clip to its length in the Task 3 table, scale to 1920×1080, and join them in order with ffmpeg's `concat` filter. Encode with `-c:v libx264 -crf 26 -preset slow -pix_fmt yuv420p -movflags +faststart -an`. Write to `apps/onboarding/public/video/tour.mp4`. If the file is over 6 MB, raise `-crf` by 2 and repeat.

Verify: `ffprobe -v error -show_entries format=duration -of csv=p=0 apps/onboarding/public/video/tour.mp4` prints a value between 35.5 and 36.5.

- [ ] **Step 6: Poster** from the first second of the maker shot

```bash
ffmpeg -y -ss 1 -i apps/onboarding/public/video/tour.mp4 -frames:v 1 -q:v 3 apps/onboarding/public/video/tour-poster.jpg
```

- [ ] **Step 7: Captions.** Replace `public/video/tour.en.vtt` with:

```
WEBVTT

00:00:00.300 --> 00:00:03.800
Sell what you make from your own online shop.

00:00:04.300 --> 00:00:11.700
Add a product: a photo, a name, a price.

00:00:12.300 --> 00:00:16.700
Publish. It's live on your shop.

00:00:17.300 --> 00:00:21.700
Share your link.

00:00:22.300 --> 00:00:29.700
Customers pay. The order lands with you.

00:00:30.300 --> 00:00:35.700
Create your online shop. Ninety days free, no card needed.
```

- [ ] **Step 8: Change `app/page.tsx`**

- Add `default` to the hero `<track>`.
- Hero figcaption text becomes `▶ Watch how it works · 36 sec`.
- Hero video `aria-label` becomes `How Mark8ly works: a maker adds a product, publishes it, shares the link, and receives a paid order`.
- `VideoObject`: `name: "How Mark8ly works"`; `description: "Thirty-six seconds: add a product, publish it, share your shop link, and receive a paid order."`; `duration: "PT36S"`; `uploadDate` set to the day of this commit in the existing format with the `+11:00` offset. `@id`, `thumbnailUrl` and `contentUrl` are unchanged.

- [ ] **Step 9: Run everything**

Run: `npm test && npm run check-types && npm run lint && npm run build`
Expected: all pass; `/` is `○ (Static)`.

- [ ] **Step 10: Watch it** on the dev server at 390px and 1280px, start to finish, with captions. Confirm no shot shows "Bondi" or the beach hero.

- [ ] **Step 11: Commit**

```bash
git add -A apps/onboarding
git commit -m "feat(onboarding): shorter product film that opens on the maker"
```

**Not in this plan:** the vertical cut (`public/video/tour-reels.mp4`). The page does not use that file; it is a social asset and needs its own vertical footage. It stays as it is until the owner asks for it.

---

## After release

Not code, and the owner's to do: show the page to three people who have never seen Mark8ly, on their own phones, for thirty seconds, and ask what it is and what they would do first. Check the homepage's search rankings a few weeks after release, since three text sections came off the page.
