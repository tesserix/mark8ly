# How-to videos Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Short silent captioned videos of the real admin, one task each, shown where owners get stuck (setup checklist steps, empty screens), listed in the admin Help Center and on mark8ly.com/help.

**Architecture:** One catalogue in `packages/ui` lists every video (title, summary, length, file names, where it attaches) and a shared player renders it. The video files live in the marketing app's public folder and are served from the marketing site to both apps. The admin gets a "Watch how" link that opens the player in a dialog, a How-to videos section in the Help Center and its own page; the public help page lists the same videos. The controller captures each video's screens through the owner's signed-in Chrome on the development store, and an ffmpeg script assembles them, like the homepage film.

**Tech Stack:** Next.js 16 / React 19 (apps/admin, apps/onboarding), `packages/ui`, the browser tool (capture), ffmpeg, vitest (admin), Playwright unit runner (onboarding).

**Spec:** `docs/superpowers/specs/2026-12-14-how-to-videos-design.md`

## Global Constraints

- Silent, captions on by default (`<track default kind="captions">`), every frame a real Mark8ly screen. No YouTube, Vimeo or other third-party embeds.
- 30–90 seconds each, under 4 MB each.
- Lists and links never load video data until opened: `preload="none"` and a poster image.
- No real customer names or emails on screen or in captions; only `example.com` addresses.
- Titles say what the owner will be able to do, in the admin's plain voice. Link label: "Watch how · <N> min" (minutes rounded up; under a minute reads "1 min").
- The first set, in order: 1 Add your first product · 2 Make another product from one you have · 3 Add your logo and choose a theme · 4 Write your return policy and other pages · 5 Connect payments · 6 Set up shipping · 7 Share your shop link · 8 Your first order: pack, ship, mark fulfilled.
- Videos 1 and 2 are recorded after guided setup ships; this plan records 3–8. A catalogue entry with no recording is hidden everywhere.
- The admin Help Center lives at Support → Help Center (`/support/help`); the owner asked for the videos there.
- The marketing site stays statically rendered; the admin's dashboard must not get heavier (the player is lazy and only mounts on open).
- Commits carry no AI attribution (global CLAUDE.md).

## Review Focus

1. A catalogue entry marked recorded whose files are missing would show a broken player in production. → Task 1 test `every recorded video has its video, poster and captions files`.
2. The marketing site URL differs per stage (dev.mark8ly.com vs mark8ly.com); the admin must load videos from its own stage's marketing host, never production from development. → Task 1 test `videoUrl uses the base it is given`, Task 2 test `Watch how link plays from NEXT_PUBLIC_MARKETING_URL`.
3. Keyboard users: the dialog opens from the link, closes with Escape and returns focus to the link. → Task 2 test `Escape closes and returns focus`.
4. A seller on a phone: the dialog's video fits the screen width and the captions are readable. → Task 2 test `dialog video is full-width` (class assertion) and the Task 5 caption check.
5. A video recorded on development leaking a real email or store name. → Task 5 check `no non-example.com email in any caption, and the recording script masks emails before capture`.

---

### Task 1: Catalogue and shared player

**Files:**
- Create: `packages/ui/src/howto/videos.ts`, `packages/ui/src/howto/HowToVideo.tsx`, `packages/ui/src/howto/index.ts`
- Modify: `packages/ui/package.json` (export `./howto` the way other subpaths such as `./faq-accordion` are exported)
- Create: `apps/onboarding/public/video/howto/.gitkeep`
- Test: `apps/onboarding/tests/unit/howto-catalogue.spec.ts`

**Interfaces:**
- Produces:
  - `export type HowToPlacement = "checklist" | "empty-products" | "empty-orders" | "payments" | "shipping" | "branding" | "policies" | "product-page" | "dashboard-share"`
  - `export interface HowToVideo { id: string; order: number; title: string; summary: string; seconds: number; recorded: boolean; checklistKeys: string[]; placements: HowToPlacement[]; screen: string }` — `screen` is the admin path the video shows; files are derived from `id`: `/video/howto/<id>.mp4`, `<id>.jpg` (poster), `<id>.en.vtt`.
  - `export const HOW_TO_VIDEOS: readonly HowToVideo[]` — the eight entries in the Global Constraints order, all `recorded: false` until Task 5. Ids: `add-product`, `copy-product`, `logo-and-theme`, `policies`, `payments`, `shipping`, `share-link`, `first-order`. checklistKeys: add-product → `has_product`; logo-and-theme → `has_brand_assets`, `has_storefront_theme`; policies → `has_return_policy`; payments → `has_payment_provider`; shipping → `has_shipping_carrier`; first-order → `has_first_order`.
  - `export function recordedVideos(): HowToVideo[]` (sorted by `order`)
  - `export function videoFor(placement: HowToPlacement): HowToVideo | undefined` and `videoForChecklistKey(key: string): HowToVideo | undefined` (recorded only)
  - `export function videoUrl(base: string, id: string, kind: "mp4" | "jpg" | "vtt"): string` — joins without a double slash; `base` "" gives a root-relative path.
  - `export function minutesLabel(seconds: number): string` → `"Watch how · 1 min"` for ≤60s, else rounded up.
  - `<HowToVideo video={v} base={string} autoPlay?={boolean} className? />` — `<video controls playsInline preload="none" poster>` with `<source type="video/mp4">`, `<track default kind="captions" srcLang="en" label="English">`, `aria-label` = title; `autoPlay` only when opened in a dialog.

- [ ] **Step 1: Write the failing test** `howto-catalogue.spec.ts`: eight entries in the stated order with unique ids; `every recorded video has its video, poster and captions files` (checks `apps/onboarding/public/video/howto/`) and each mp4 is ≤ 4 MB; `minutesLabel(45) === "Watch how · 1 min"`, `minutesLabel(61) === "Watch how · 2 min"`; `videoUrl uses the base it is given` (`videoUrl("https://dev.mark8ly.com", "payments", "mp4") === "https://dev.mark8ly.com/video/howto/payments.mp4"`, trailing slash on base handled, `""` → `/video/howto/payments.mp4`); `recordedVideos()` excludes unrecorded entries.
- [ ] **Step 2: Run** `npm test -w @mark8ly/onboarding -- tests/unit/howto-catalogue.spec.ts`. Expected: FAIL (module missing).
- [ ] **Step 3: Implement** the catalogue, helpers and player.
- [ ] **Step 4: Run** the same, plus `npm run build -w @mark8ly/onboarding` (homepage still `○`). Expected: PASS.
- [ ] **Step 5: Commit** `feat(ui): how-to video catalogue and player`.

### Task 2: "Watch how" in the admin

**Files:**
- Create: `apps/admin/components/support/WatchHowLink.tsx`, `apps/admin/components/support/HowToVideoDialog.tsx`
- Modify: `apps/admin/components/dashboard/SetupChecklist.tsx` (each step with a recorded video for its key shows the link), `apps/admin/components/products/ProductsListEmpty.tsx`, `apps/admin/components/orders/OrdersListEmpty.tsx`, the empty state of the payments and shipping settings pages and the branding/policies settings (find each by reading the page; attach only where the screen has an empty or first-time state), the product page beside the duplicate button (`placements: "product-page"`), and the dashboard: when `has_product` is done and `has_first_order` is not, a line "Share your shop link" with the link for `share-link`.
- Test: `apps/admin/components/support/WatchHowLink.test.tsx`, plus one assertion in `SetupChecklist` and `ProductsListEmpty` tests

**Interfaces:**
- Consumes: Task 1 `videoFor`, `videoForChecklistKey`, `minutesLabel`, `HowToVideo` component.
- Produces: `<WatchHowLink placement={HowToPlacement} />` and `<WatchHowLink checklistKey={string} />` — render nothing when there is no recorded video; otherwise a small poster thumbnail plus `minutesLabel(...)` text button that opens `HowToVideoDialog`. Video base: `process.env.NEXT_PUBLIC_MARKETING_URL` (already used by the admin for its marketing links; read how and reuse).
- Dialog: the admin's existing dialog from `@tesserix/web` (check its exports for a general Dialog; `AlertDialog` is used for confirms — do not use a confirm for this). Title = video title; body = player full-width plus the one-line summary underneath. Escape closes and returns focus to the link. The player is lazy-loaded (`next/dynamic` or `React.lazy`) so pages without an opened dialog don't load it.

- [ ] **Step 1: Write the failing tests:** `renders nothing without a recorded video`; `shows "Watch how · 1 min" and opens the dialog`; `Watch how link plays from NEXT_PUBLIC_MARKETING_URL` (source src starts with the env value); `Escape closes and returns focus`; `dialog video is full-width`; checklist test: a step whose key has a recorded video shows the link and one without does not; products empty test: the link appears when `add-product` is recorded (mock the catalogue); `every checklist key a video names exists in the checklist` (each `checklistKeys` entry in `HOW_TO_VIDEOS` is a step key in `SetupChecklist`'s step list — export the list or its keys if needed).
- [ ] **Step 2: Run** `npm test -w @mark8ly/admin -- components/support components/dashboard components/products`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same, `npm test -w @mark8ly/admin`, the typecheck and the hooks lint on touched files. Expected: PASS.
- [ ] **Step 5: Commit** `feat(admin): watch how links on setup steps and empty screens`.

### Task 3: How-to videos in the admin Help Center

**Files:**
- Create: `apps/admin/app/(admin)/support/help/videos/page.tsx`, `apps/admin/components/support/HowToVideoList.tsx`
- Modify: `apps/admin/app/(admin)/support/help/page.tsx` (a "How-to videos" section at the top: the first three recorded videos as cards and "See all videos" → `/support/help/videos`), `apps/admin/lib/auth/page-access.ts` (`"/support/help/videos": { title: "How-to videos", view: "viewer" }`), `apps/admin/components/shell/AdminShell.tsx` (title mapping for the new path, after the `/support/help` branch at ~720, so it reads "How-to videos")
- Test: `apps/admin/components/support/HowToVideoList.test.tsx`, a page-access test if one covers the map

**Interfaces:**
- Consumes: Task 1 `recordedVideos`, `HowToVideo`, `minutesLabel`; Task 2 `HowToVideoDialog`.
- Produces: `<HowToVideoList videos={HowToVideo[]} />` — cards in order: poster, title, length, summary; clicking opens the dialog. Empty list → "Videos are on their way." and nothing else.

- [ ] **Step 1: Write the failing tests:** `lists recorded videos in order with title, length and summary`; `every poster image has preload-free markup` (no `<video>` element until opened); `empty catalogue shows the placeholder line`; the `/support/help/videos` route is in page-access with viewer access.
- [ ] **Step 2: Run** `npm test -w @mark8ly/admin -- components/support lib/auth`. Expected: FAIL.
- [ ] **Step 3: Implement.** The static `videos` folder wins over the `[slug]` route; confirm in the build output.
- [ ] **Step 4: Run** the same, `npm test -w @mark8ly/admin`, typecheck, lint. Expected: PASS.
- [ ] **Step 5: Commit** `feat(admin): how-to videos in the help center`.

### Task 4: Public list on mark8ly.com/help

**Files:**
- Modify: `apps/onboarding/app/help/page.tsx` (a "Watch how it works" section above the FAQ categories)
- Test: `apps/onboarding/tests/unit/help-videos.spec.ts`

**Interfaces:**
- Consumes: Task 1 `recordedVideos`, `HowToVideo` (base `""`: same site).
- Produces: a section listing each recorded video with title, length and summary, the player inline with `preload="none"` and the poster. Hidden when nothing is recorded. Each video adds a `VideoObject` to the page's JSON-LD (name, description, thumbnailUrl, contentUrl, duration `PT<seconds>S`, uploadDate from the catalogue — add `uploaded: string` (ISO date) to `HowToVideo` in this task and set it in Task 5).

- [ ] **Step 1: Write the failing tests** (source scan + route import): the section renders one entry per recorded video in order; every `<video>` has `preload="none"` and a default captions track; JSON-LD has one VideoObject per recorded video with a matching `duration`; nothing renders when none are recorded.
- [ ] **Step 2: Run** `npm test -w @mark8ly/onboarding -- tests/unit/help-videos.spec.ts`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same, `npm test -w @mark8ly/onboarding`, `npm run build -w @mark8ly/onboarding` (`/help` and `/` still static). Expected: PASS.
- [ ] **Step 5: Commit** `feat(onboarding): how-to videos on the help page`.

### Task 5: Record videos 3–8

**Files:**
- Create: `docs/marketing/assets/howto/record.md` (screens per video), `docs/marketing/assets/howto/build.sh` (stills → mp4 with captions-aligned timing, poster), `docs/marketing/assets/howto/captions/<id>.en.vtt` (source captions), `docs/marketing/assets/howto/README.md` (how to re-record one video)
- Create: `apps/onboarding/public/video/howto/<id>.mp4`, `<id>.jpg`, `<id>.en.vtt` for logo-and-theme, policies, payments, shipping, share-link, first-order
- Modify: `packages/ui/src/howto/videos.ts` (`recorded: true`, real `seconds`, `uploaded`)
- Test: Task 1's catalogue test (now exercises real files) and `apps/onboarding/tests/unit/howto-captions.spec.ts`

**Interfaces:**
- Consumes: the development demo store; Task 1 file naming.
- Recording rules:
  - Captured by the controller through the owner's signed-in Chrome on the development admin (`the-bondi-store-admin.dev.mark8ly.com`), with the browser tool: one sharp screenshot per step of the task, at a phone-readable zoom. No login files, no credentials in scripts or the repo. Never the production store.
  - Before every capture, replace any email not ending in `@example.com` and any customer name on screen with example values (a page script run before each screenshot, as for the homepage film).
  - Payments and shipping videos stop before any real credential entry; they show where to connect and what the owner will see, with no keys typed.
  - Saves are allowed only on the development store, and each scenario uses throwaway data it created or puts things back.
  - `docs/marketing/assets/howto/record.md` replaces `record.mjs`: the ordered list of screens per video, so any video can be re-captured.
- Assemble: the stills become the video with ffmpeg (slow zoom per still, as `docs/marketing/assets/homepage-film/build-film.sh` does), one caption cue per still.
- Cut: H.264, CRF tuned to stay ≤ 4 MB, 30–90 s, `-movflags +faststart`, no audio track, poster = a frame showing the finished result.

- [ ] **Step 1: Write the failing test** `howto-captions.spec.ts`: every recorded video's `.vtt` parses as WEBVTT, its last cue ends within the video's `seconds`, and `no non-example.com email in any caption`.
- [ ] **Step 2: Run** `npm test -w @mark8ly/onboarding -- tests/unit/howto-captions.spec.ts tests/unit/howto-catalogue.spec.ts`. Expected: PASS vacuously before recording (no recorded entries) — then mark one entry recorded without files and confirm the catalogue test FAILS on the missing files.
- [ ] **Step 3: Record and cut** the six videos; write captions; flip the entries to recorded with real lengths and dates.
- [ ] **Step 4: Run** both tests, `npm test -w @mark8ly/onboarding`, and the admin suite (Tasks 2–3 now show real entries). Look at three frames from each video and confirm no real email, name or store-identifying text. Expected: PASS.
- [ ] **Step 5: Commit** `feat(howto): record the first six how-to videos`.

---

## Order and release

Tasks 1–4 ship the surfaces with nothing visible (no recorded entries). Task 5 makes them appear. Videos 1 (`add-product`) and 2 (`copy-product`) are recorded after guided setup changes the product screen; flipping them to recorded is then a one-line change plus the files.
