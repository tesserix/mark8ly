# How-to videos — design

Date: 2026-12-14
Status: approved by the owner, 2026-12-14
Decisions: the owner handed every decision to the builder ("u decide"), so
everything below is the builder's call unless marked otherwise.

## Why

New owners do not know what to do after signing up. One asked for a product
to be created for him so he could copy it. The homepage feedback was the
same: too much text, not willing to read. The admin's help today is long
written articles (`apps/admin/content/help/*.md`), which these owners skip.

A 30 to 90 second video of the exact screen, doing the one thing they are
stuck on, answers "how do I…" without reading.

## Goals

1. Each common first-week task has one short video showing it done on the
   real admin.
2. An owner meets the right video where they get stuck, without looking for
   it: on the setup checklist step, and on the empty screen for that task.
3. All the videos are also on one page, so an owner can watch them in order.

## Non-goals

- Voice-over or music. Silent with captions on by default, as the homepage
  film. Voice-over can come later.
- Videos for shoppers, or for advanced features (campaigns, gift cards, SSO,
  webhooks, the CLI).
- A video player, analytics or course platform. The browser's own player is
  used.
- Generated (AI) footage. Every frame is a real Mark8ly screen.

## Anti-goals

- YouTube, Vimeo or any third-party embed: they add tracking and cookies to
  the admin, and a banner to explain them.
- Real customer names, emails or orders on screen.
- Videos that drift out of date silently. Each one names the screen it shows,
  so a change to that screen flags the video for re-recording.

## The first set

Eight videos, matching the setup checklist and the first order:

| # | Title | Shown on |
| --- | --- | --- |
| 1 | Add your first product | Checklist "first product"; empty Products list |
| 2 | Make another product from one you have | Product page, beside "Make another like this" |
| 3 | Add your logo and choose a theme | Checklist "logo" and "theme"; Branding settings |
| 4 | Write your return policy and other pages | Checklist "return policy"; Policies tab |
| 5 | Connect payments | Checklist "payments"; Payments settings when none connected |
| 6 | Set up shipping | Checklist "shipping"; Shipping settings when empty |
| 7 | Share your shop link | Dashboard after the first product is published |
| 8 | Your first order: pack, ship, mark fulfilled | Checklist "first sale"; empty Orders list |

Titles say what the owner will be able to do, in the admin's plain voice.

## Where they appear

**On the task.** The checklist step and the matching empty screen show a
small "Watch how · 1 min" link with the video's poster. It opens the video
in a dialog over the page, so the owner stays where they are. Closing it
returns them to the task.

**One page.** Support → **How-to videos** lists all eight in order, each with
poster, title, length and one line of what it covers. It sits beside the
existing Help articles.

**Public too.** The same list is on `mark8ly.com/help`, under a "Watch how it
works" section, so someone deciding whether to sign up can see the real
admin. It reuses the homepage film's player markup.

## How they are made

- **Recorded on development**, on a demo store seeded for the purpose, with
  example.com customers and example orders only.
- **Scripted.** Each video is a Playwright script that drives the admin at a
  phone-readable zoom and records the screen. Re-recording after a screen
  changes is re-running one script, not a manual session.
- **Cut** with ffmpeg: trimmed, sped up where the screen waits, captions
  written as a `.vtt` track per video, a poster frame. Under 4 MB each.
- **Served** from `mark8ly.com/video/howto/`, beside the homepage film, so the
  admin and the public site share one copy. *(The admin and marketing apps
  are separate Next.js apps on different hosts; the files live in the
  marketing app's public folder.)*
- **Listed** in one data file both apps read: id, title, one-line summary,
  length, file names, the admin screen it shows, and the checklist key or
  page it attaches to.

## Timing with guided setup

Guided store setup (approved design, not yet built) simplifies the product
screen and adds the example product. Videos 1 and 2 show that screen, so they
are recorded after guided setup ships. The other six can be recorded now.
The page and the "Watch how" links ship with whichever videos exist; a
checklist step without a video yet simply has no link.

## Constraints

- The admin's help pages stay readable without the videos: captions on, a
  text summary beside each video.
- Accessibility: captions on by default, an `aria-label` per video, the
  dialog closes with Escape and returns focus to the link.
- Videos load only when opened (`preload="none"` in lists, a poster image
  instead), so the dashboard does not get heavier.
- The marketing site stays statically rendered.

## Left to the builder

- The dialog component (use the admin's existing dialog).
- Exact caption wording per video.
- The demo store's seed data and the recording scripts' structure.
- Whether "How-to videos" is its own route or a tab on Help.

## Tests

- Every entry in the data file has its video, poster and captions file.
- Every checklist key a video names exists in the checklist.
- The How-to videos page lists the entries in order; each video has a
  default captions track and `preload="none"`.
- The dialog opens from a checklist step and closes with Escape, returning
  focus.
- No customer email outside `example.com` appears in any caption file.

## Open questions

None.
