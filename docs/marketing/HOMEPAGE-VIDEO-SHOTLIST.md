# Homepage video: what to record and generate

How the 32-second homepage video was made, and what to record to redo it.
Design: `docs/superpowers/specs/2026-12-13-homepage-clarity-design.md`.

## Where things stand

A 32-second cut is in `apps/onboarding/public/video/tour.mp4`. It is silent,
with captions on by default.

| Seconds | Scene | Source |
| --- | --- | --- |
| 0–4 | Sorting order slips | Flow clip 1 |
| 4–8 | Sign-up form | Capture of mark8ly.com/onboarding (typed in, not submitted) |
| 8–14 | New product form | Capture of the dev admin (typed in, not saved) |
| 14–18 | Product page | Capture of the public demo shop |
| 18–22 | Tapping the phone among the clothes | Flow clip 3, with the shop's product page on the phone |
| 22–25 | Checkout | Capture of the public demo shop |
| 25–28 | Packing the parcel as the order arrives | Flow clip 4, with the admin's order page on the phone |
| 28–32 | End card | From the previous film |

Flow clip 2 (clearing the table) is no longer in the film.

The captures, the Flow clips and the build scripts are in
`docs/marketing/assets/homepage-film/`. Run
`build-film.sh <captures dir> <work dir> <apps/onboarding>`; the work dir
needs `old.mp4` (the previous film, for the end card) and `badge.png`.
`phone-screen.sh` puts a capture behind a clip's green phone screen.

What was staged, so nobody mistakes it for the product as it is:

- The two phone captures were taken from the production demo shop and its
  admin in Chrome's device mode. The shop's name bar and demo banner are
  hidden. On the order page the customer's name and email were replaced on
  screen before capturing.
- Flow clip 4 is turned 180 degrees, because its phone lies notch-down.
- The 14–18s product page uses a step photo in place of the shop's product
  photo, from when the demo shop stamped its name across photos.
- The admin's order page is wider than a phone screen, so its right edge is
  cut off on the phone in the film. That is how it looks on a phone today.

## What to hand over

Five files in one folder, named as below. Each is 1920×1080. No sound is
needed. The sixth clip, the end card, is cut from the current video when the
new one is assembled.

| File | Length | What it shows | How |
| --- | --- | --- | --- |
| `1-maker.mp4` | 4s | A maker at a workbench with their products, phone in hand | Flow |
| `2-add-product.mp4` | 8s | Adding a product: photo, name, price | Screen recording |
| `3-publish.mp4` | 5s | Pressing "Create and publish", then the product page on the shop | Screen recording |
| `4-share.mp4` | 5s | A person sending a link from their phone | Flow |
| `5-order.mp4` | 8s | A customer paying at checkout, then the order in the admin | Screen recording |

## Flow prompts

**Shot 1, `1-maker.mp4`:**

> A potter in her thirties in a small home studio in Jaipur, morning light
> from a window, standing at a wooden workbench with a row of finished
> ceramic mugs, looking at a phone in her hand and smiling slightly. Static
> camera, shallow depth of field, warm neutral colours, calm and unhurried.
> No text, no logos, no screens visible. 16:9.

**Shot 4, `4-share.mp4`:**

> A man in his thirties at an outdoor cafe table in Sydney, a small parcel
> beside his coffee, tapping send on his phone. The phone screen faces away
> from the camera. Static camera, soft daylight, warm neutral colours, calm
> and unhurried. No text, no logos, no screens visible. 16:9.

If Flow puts text, a logo or a readable screen in a shot, generate it again.
Those are the three things the video must not invent.

## Rules for the screen recordings

- Record on the demo store's admin and shop, signed in as usual.
- Zoom the browser to 150% so the words are readable on a phone.
- One action per recording. Move the mouse slowly. Leave no typing mistakes
  in.
- For shots 3 and 5, stay on a product page and the checkout. Do not show
  the shop's home page or its name banner.
- Customer names and emails on the order screen must be example.com
  placeholders, as in the current video.

## Captions the video will carry

| Time | Caption |
| --- | --- |
| 0–4s | Sell what you make from your own online shop. |
| 4–12s | Add a product: a name, a price, how many you have. (Change to "a photo, a name, a price" once the recording shows a photo being added.) |
| 12–17s | Publish. It's live on your shop. |
| 17–22s | Share your link. |
| 22–30s | Customers pay. The order lands with you. |
| 30–36s | Create your online shop. Ninety days free, no card needed. |

## What happens next

Once the five files exist, the video is assembled and swapped in by Task 4 of
`docs/superpowers/plans/2026-12-13-homepage-clarity.md`.
