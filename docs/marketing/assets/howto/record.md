# How-to videos: screens to capture

Each video is a handful of stills of the development admin
(`the-bondi-store-admin.dev.mark8ly.com`) and the development storefront, assembled by
`build.sh`. Never capture the production store.

## Re-recording one video

1. Sign in to the development admin in Chrome. Browser window about 1500×810 (so the admin
   renders as on a laptop); no login files or credentials in scripts or the repo.
2. Before every screenshot, run a page script that replaces any email not ending in
   `@example.com` and any customer name with example values, and that the signed-in user
   shows as "John Doe". Hide the mouse pointer (move it off the page).
3. Save one PNG per screen below, named `<id>-<n>.png`, into one folder.
   Saves are allowed on the development store only, with throwaway data you put back.
   Payments and shipping stop before any key is typed.
4. Run `docs/marketing/assets/howto/build.sh <stills dir> apps/onboarding/public/video/howto <id>`.
   It writes `<id>.mp4`, `<id>.jpg` and `<id>.en.vtt`, and copies the captions to `captions/`.
   Change caption text or seconds per still in the `SHOTS` table at the top of the script.
5. Set `seconds` in `packages/ui/src/howto/videos.ts` to the printed length rounded up, and
   `uploaded` to today. Watch three frames and check for real emails or names.

Storefront stills get the "Demo store" badge (`badge.png`).

## logo-and-theme

| # | Screen | What is shown | Masked |
|---|---|---|---|
| 1 | Store → Branding, Identity tab (`/settings/themes`) | Logo and favicon uploads | Signed-in name |
| 3 | Branding, Theme tab, scrolled to "Mode, palette, background" | Light/Dark, palette list, background choices | Signed-in name |
| 4 | Same, close-up strip of Palette and Background | The choices, readable on a phone | — |
| 5 | Storefront home page | Header logo and theme colours | — (badge) |

(Still 2 was an earlier capture that was not used; numbering is kept so re-captures line up.)

## policies

| # | Screen | What is shown | Masked |
|---|---|---|---|
| 1 | Branding, Policies tab (`/settings/themes?tab=policies`) | The tab and the Return policy box | Signed-in name; policy email is `returns@example.com` |
| 2 | Same, scrolled | Full return policy text and Save changes | Signed-in name |
| 3 | Branding, Pages tab | Pages list: FAQ, Shipping & Returns, Our story, Contact, Terms, Privacy | Signed-in name |
| 4 | Storefront `/policies/returns` | The return policy as shoppers see it | — (badge) |

## shipping

| # | Screen | What is shown | Masked |
|---|---|---|---|
| 1 | Selling → Shipping (`/settings/shipping`) | Ships from: warehouses | Signed-in name; phone numbers are 555 examples |
| 2 | Same, scrolled to Delivery | Mark8ly shipping, included, no API key | Signed-in name |
| 3 | Same, scrolled to Your delivery partners | Shippit (not connected), carrier card with key hidden as `****`, "How do you ship?" | Signed-in name; no key typed |

## share-link

| # | Screen | What is shown | Masked |
|---|---|---|---|
| 1 | Store setup → Stores (`/settings/stores`) | Your stores: the shop's address | Signed-in name |
| 2 | Same, close-up strip of the store row | `the-bondi-store.mark8ly.com` | — |
| 3 | Storefront product page | A product page as a customer sees it | — (badge) |

## first-order

| # | Screen | What is shown | Masked |
|---|---|---|---|
| 1 | Operations → Orders (`/orders`) | Orders list with status, payment, fulfilment | Customer names and emails replaced (`Priya S.`, `tomw@example.com` …) |
| 2 | An order's detail page | Status timeline, Mark fulfilled / Cancel order / Issue refund, courier and tracking | Customer name |
| 3 | Same, scrolled | Items, personalisation, Edit tracking, Mark delivered, invoice | Customer name, including the personalisation text |
