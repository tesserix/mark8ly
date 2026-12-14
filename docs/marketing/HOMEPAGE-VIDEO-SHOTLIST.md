# Homepage video: what to record and generate

The homepage needs a new 36-second video. This is the list of clips to make.
Design: `docs/superpowers/specs/2026-12-13-homepage-clarity-design.md`.

## Where things stand

A 32-second cut is in `apps/onboarding/public/video/tour.mp4`. It opens on a
Flow clip, shows the real screens as stills with a slow zoom, and is silent,
with captions on by default.

| Seconds | Scene | Source |
| --- | --- | --- |
| 0–4 | Seller sorting order slips | Flow clip `flow/1-hook-sorting-order-slips.mp4` |
| 4–8 | Sign-up form | Fresh capture of mark8ly.com/onboarding (typed in, not submitted) |
| 8–14 | New product form | Fresh capture of the dev admin (typed in, not saved) |
| 14–18 | Product page | Fresh capture of the public demo shop |
| 18–22 | Seller clears the table and picks up the phone | Flow clip `flow/2-turn-clears-table-picks-phone.mp4`, sped up to 4s |
| 22–28 | Checkout, then the orders list | Fresh captures; customer names and emails replaced on screen |
| 28–32 | End card | From the previous film |

The captures and the build script are in `docs/marketing/assets/homepage-film/`.
Run `build-film.sh <captures dir> <work dir> <apps/onboarding>`; the work dir
needs `old.mp4` (the previous film, for the end card) and `badge.png`.

Two things were staged for the film and are not what the demo shop shows:

- The demo shop stamps "The Bondi Store" across product photos. The product
  page capture uses the step photo in its place.
- The shop's name bar and demo banner are hidden in the shop captures.

## Flow clips

Four raw Flow clips are in `docs/marketing/assets/homepage-film/flow/`. Each is
6 seconds, 1080×1920 portrait, at 24fps. The film crops a 16:9 band out of
each one, so a clip framed for portrait loses its top and bottom.

| File | Shot | In the film |
| --- | --- | --- |
| `1-hook-sorting-order-slips.mp4` | Hook: sorting paper order slips | 0–4s |
| `2-turn-clears-table-picks-phone.mp4` | Turn: clears the table, picks up the phone | 18–22s |
| `3-share-green-screen-phone.mp4` | Share: taps a phone with a green screen | Not yet |
| `4-order-packing-shirt.mp4` | Order arriving: packs a shirt in a mailer | Not yet |

Clips 3 and 4 show a green phone screen. They stay out of the film until a
screen recording is composited onto the phone.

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
