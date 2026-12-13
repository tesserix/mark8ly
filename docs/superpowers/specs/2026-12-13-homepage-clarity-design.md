# Homepage clarity — design

Date: 2026-12-13
Status: draft, awaiting owner approval
Build order: first, ahead of guided store setup.

## Why

Feedback from a real first-time visitor to mark8ly.com:

- "Too much text", which he was not willing to read.
- The video "is about the Bondi store", which did not seem related to him.

He left without understanding what Mark8ly is or how he would use it.

## What is actually on the page today

`apps/onboarding/app/page.tsx` renders ten sections in this order: Hero,
Testimonials, Tour, HowItWorks, Features, Pricing, Faq, Comparison,
Manifesto, FinalCta.

- **Hero.** The headline is clear ("Create your online shop. Take orders
  and payments in one place."). The picture beside it is a product page
  from The Bondi Store, and the second button is "see the demo store".
- **Tour video** (`public/video/tour.mp4`, 60s). It does show the owner's
  side: add a product, publish, a customer buys, the order arrives. But it
  opens on, and its poster image is, The Bondi Store's beach homepage with
  the line "For the long summer". Before pressing play, a visitor sees an
  advert for a beach shop. The screens are also shown whole and small, so
  they are hard to read, worst on a phone.
- **HowItWorks.** Three photos with three steps. This is the plainest
  explanation on the page and it sits fourth.
- **Features, Comparison, Manifesto.** Mostly prose. Three of the ten
  sections, and most of the reading.

So the content is largely right. The order, the amount, and the first
frame of the video are wrong.

## Goals

1. Within five seconds, on a phone, a visitor can say what Mark8ly is:
   a way to have your own online shop.
2. Within thirty seconds they can say how they would use it: add products,
   share the link, get paid.
3. The page can be understood from pictures and headings alone.

## Non-goals

- A new headline. The complaint was not about the headline, and it feeds
  the page title, the Open Graph title and the OG image
  (`lib/copy/home.ts`). It stays. *(My call.)*
- Pricing changes, new testimonials, new comparison content.
- The other marketing pages (`/shopify-alternative`, `/etsy-alternative`,
  guides, and so on) and the onboarding wizard.
- A/B testing infrastructure.

## Anti-goals

- Generated footage of screens that do not exist in the product. Every
  screen in the video is a real Mark8ly screen.
- Generated people presented as real customers. Testimonials stay real.
- Autoplay with sound, popups or urgency. The brand spec in
  `docs/marketing/HIGGSFIELD-BRIEF.md` still applies.
- Making the homepage dynamic. It must stay statically prerendered
  (`tests/unit/homepage-static-render.spec.ts`).

## Design

### Page order

Ten sections become six:

1. **Hero**
2. **How it works**
3. **Testimonials**
4. **Pricing**
5. **FAQ**
6. **Final call to action**

Removed from the homepage:

- **Tour** as a separate section. The video moves into the hero.
- **Features.** Its three screenshots are what the new video shows.
- **Comparison.** The dedicated comparison pages already cover it. Keep a
  single link to them from the FAQ or footer.
- **Manifesto.** Its three points move to `/about` if they are not already
  there.

### Hero

- Headline, subtitle and terms line unchanged.
- The Bondi Store product-page picture is replaced by the new video,
  showing its poster until played. Not autoplaying. Controls and captions
  stay as they are now.
- Primary button unchanged ("start", to `/onboarding`).
- The demo-store button is relabelled "See an example shop" so it reads as
  an example of what you get, not as the thing being sold.
- On a phone the order is headline, buttons, video.

### How it works

The existing three steps and photos, moved up to second place.

- Step titles stay: add your products, share your store, receive and
  dispatch orders.
- Body text under each is cut to one short line. Step 1 drops "Connect
  your payment provider", which is a fourth idea hiding in a three-step
  list.

### The new video

Length: 30 to 40 seconds. Cut for 16:9 and for vertical (the existing
`tour-reels.mp4` slot). Captions burned in and a `.vtt` track, as today.

| Time | Picture | Source | Caption |
| --- | --- | --- | --- |
| 0–4s | A maker at a bench with their products, phone in hand | Flow | "Sell what you make from your own online shop." |
| 4–12s | Adding a product: photo, name, price | Real admin, screen recorded, zoomed to the form | "Add a product: a photo, a name, a price." |
| 12–17s | Pressing publish; the product on the shop | Real screens | "Publish. It's live on your shop." |
| 17–22s | Sending the shop link from a phone | Flow | "Share your link." |
| 22–30s | A customer pays at checkout; the order appears in the admin | Real screens | "Customers pay. The order lands with you." |
| 30–36s | End card: headline, terms line, mark8ly.com | Existing end card | as today |

Rules for the cut:

- **Poster frame** is the maker shot with the words "How Mark8ly works ·
  40 seconds" on it. Never a storefront homepage.
- **Screen recordings** are zoomed in so the text is readable on a phone,
  one action per shot.
- **The demo store's name and beach hero do not appear.** Record the
  storefront shots on a product page, where the shop's branding is small.
  The "Demo store" badge stays on any demo-store shot.
- **Flow** is used only for the two human shots. No interface, no text and
  no logos are generated.
- Voice and music follow the existing brand spec. A silent, captioned cut
  is acceptable for the first release.

The add-a-product shots depend on the product screen. If guided store setup
changes that screen soon after, those eight seconds need re-recording.
That is accepted: the homepage ships first.

### Who does what

- **Owner:** generates the two Flow shots and records the screens, or
  hands over the recordings to be cut.
- **Builder:** writes the Flow prompts and the shot list into
  `docs/marketing/`, cuts and captions the video with ffmpeg, replaces the
  files in `public/video/`, and changes the page.

The page change does not wait for the video. It ships with the existing
video in the hero, given a new poster frame cut from the existing footage
at the "Add a product" scene, and the video file is swapped when the new
cut is ready. *(My call.)*

## Constraints

- The `VideoObject` JSON-LD in `buildHomeJsonLd` describes the video. Its
  duration, description and upload date must match the new file.
- The `screenshot` list in the JSON-LD reads from the `FEATURES` array. If
  the Features section is removed, keep the JSON-LD truthful: list only
  images the page still shows.
- Removing three text sections removes words search engines currently
  read on the homepage. This is a deliberate trade for clarity. Check
  rankings for the homepage a few weeks after release.
- `tests/e2e/testimonials.spec.ts` finds the testimonials section by its
  heading. Keep the heading or update the test.
- Video file under about 6 MB, `preload="metadata"`, as today.
- Accessibility as today: captions track, descriptive `aria-label`, alt
  text on the step photos.

## Left to the builder

- Layout of the hero with a video in it, at each width.
- Exact one-line wording under each step.
- Where the comparison link goes.
- Whether the Features and Manifesto components are deleted or moved to
  `/about`. Delete unless `/about` lacks the content.

## Tests

- Homepage still prerenders statically (existing test).
- The six sections render in order; Tour, Features, Comparison and
  Manifesto headings are absent.
- JSON-LD parses, and every image and video URL in it exists in `public/`.
- Testimonials e2e still passes at desktop and phone widths.

## How we will know it worked

Show the new page to three people who have never seen Mark8ly, on their
own phones, for thirty seconds, then ask what it is and what they would do
first. That is the same test it failed. If product analytics already
records homepage-to-`/onboarding` clicks, compare the rate before and
after; no new tracking is added for this.

## Decisions (2026-12-13)

- The two Flow shots show one Indian maker (opening shot) and one
  Australian maker (sharing the link). *(My assumption, not objected to.)*
- The footer already links to the Shopify and Etsy comparison pages, so
  removing the Comparison section needs no new link.
