# Release management and release notes — design

**Status:** draft for owner review · **Date:** 2026-12-21

## Why

Mark8ly ships from `main` all day: every merge deploys to development, and
`promote-prod.yml` sends a tested commit to production after approval. Today
nothing records what each production promotion contained, support cannot see
what changed when a merchant reports a problem, and merchants never learn what
is new. Three readers need three versions of the same facts:

| Reader | Where | What they need |
|---|---|---|
| Team | GitHub Release | Full technical record: every PR, migrations, config, the commit to roll back to |
| Tesserix support | Console | Every production release with date and notes, to line up "it broke yesterday" with a change |
| Merchants | Admin "What's new" | Short plain-language notes, only for changes they would notice |

## Decisions (owner)

- **A release is one production promotion.** Development deploys never appear to merchants.
- **Version shown in the admin**, small, at the bottom of the sidebar. Clicking it opens a "What's new" page listing releases, newest first.
- **Notify quietly, only when a release has merchant notes:** a "New" dot on the version that clears once "What's new" is opened. No popup, no email per release. Email for a big change is a manual choice, outside this design.
- **Merchant notes are drafted automatically from the merged PRs, then edited and published by Tesserix in the console.** Nothing reaches merchants without that publish step.

## Decisions (builder's calls, open to change)

- **Version format** `vYYYY.MM.DD` (production UTC date), with `.2`, `.3` for a second or third promotion that day. There is no meaningful major/minor when shipping continuously from `main`.
- **The team record is a GitHub Release** created by `promote-prod.yml` after a successful production deploy, tagged `mark8ly-vYYYY.MM.DD[.n]` on the promoted commit. Body: the PR list between the previous production release and this one (the workflow already computes this list for its summary), plus a "Migrations" section listing new files under `services/marketplace-api/migrations/`. The existing CLI pre-releases are untouched.
- **The release record lives in marketplace-api**, table `releases`: version, commit SHA, released_at, the PR list (number, title), merchant notes (markdown, nullable), notes_status (`draft` | `published` | `none`), published_at, published_by operator. The workflow registers each release through an internal endpoint authenticated with the existing internal secret (the same pattern the internal routes use since #1470).
- **Merchant draft:** generated when the release is registered. Only PRs with a `feat(admin…)`, `feat(storefront…)`, `feat(support…)` or `fix(admin…)` style scope that a merchant could see are included; each becomes one bullet from the PR title, rewritten in plain words. If none qualify, notes_status starts as `none` and merchants see nothing new. *Shortcut: title-based rewrite; upgrade to an LLM-written draft only if the titles read badly in practice.*
- **Console:** marketplace-api exposes platform-admin endpoints — list releases (all, with status), read one, update notes, publish, unpublish — following the existing platformadmin pattern (operator identity, a reason on publish/unpublish, audit row). **The console UI lives in the console app, not in this repo;** this design delivers the API and a contract fixture, and the console screens are a separate change there.
- **Admin:** a "What's new" page at `/whats-new` reading published releases only; the sidebar footer shows the current production version (from the newest release, falling back to the build's commit on development). The "New" dot compares the newest published release with a per-user `last_seen_release` stored in the browser (localStorage). *Shortcut: per-browser, not per-account; upgrade to a server-side field if merchants complain about seeing the dot again on another device.*
- **Mobile apps and the CLI** keep their own versioning; they are out of scope.

## Builder's calls after review (open to change)

- **Transport.** A GitHub runner cannot reach the internal routes, and the internal secret stays out of GitHub. The workflow registers the release by **invoking the marketplace-api Lambda with its existing IAM role** (the same AWS role that deploys), sending a signed internal event; the API handles it like an internal route. No new public route, no new secret.
- **Redeploying the same commit** creates no new release: registration is idempotent on the commit SHA (unique key), and the tag/GitHub Release step skips an existing tag. A retry after a partial failure finishes whichever half is missing.
- **PR list.** Parse `(#NNNN)` from the squash-merge subjects between the previous release commit and this one. The team record keeps every commit. The merchant draft keeps only conventional titles with a merchant-visible scope; anything else is left out, and support can add it by hand in the console.
- **Previous release** is the newest `releases` row. For the first automated release, fall back to the `deployed/production` commit status the workflow already uses.
- **Production only.** `releases` holds production promotions only; "environment" is dropped. The development admin footer shows the build commit, not a release.
- **Unpublish** removes the release from "What's new". The "New" dot is computed from the newest *published* release, so it disappears too. Publish/unpublish uses the same operator capability as other platform writes, with a reason and an audit row, and is added to the capability coverage test.
- **Contract fixture** lives at `services/marketplace-api/internal/handlers/platformadmin/testdata/releases_response.json`, pinned by a golden test the same way as the tickets list (#329). The console repo reads that shape.

## Goals

- Every production promotion produces a GitHub Release and a console record, with no manual step.
- Support can answer "what changed on date X" from the console in under a minute.
- A merchant sees a change described in plain words within a day of it reaching production, and only changes that matter to them.

## Non-goals

- Release scheduling, feature flags, staged rollouts, or rollback automation.
- Per-merchant or per-country release notes.
- A public changelog website.
- Email or push notifications.

## Anti-goals (would make this a failure even if it works)

- Merchants nagged on every deploy, or shown internal fixes, PR numbers or jargon.
- Anything internal (PR titles, commit messages, migration names) reachable from the merchant admin.
- A release blocking or slowing the production promotion: registering the release and creating the GitHub Release must not fail the deploy; a failure is reported and retried by hand.

## Constraints

- No AI attribution in any release text, tag or GitHub Release (global rule).
- No credentials in workflow YAML or notes; the workflow uses existing secret names only.
- The repo is public: GitHub Release bodies must contain nothing a merchant or attacker should not read — PR titles only, no descriptions.
- The internal registration endpoint must fail closed without the internal secret.

## Left to the builder

- Exact table columns, indexes and migration number.
- Exact copy on the "What's new" page and the sidebar version.
- How the draft rewrite phrases a PR title.
- Whether the admin reads releases through the existing marketplace-api client or a new route.

## Timing

Code freeze for launch (owner, 21 Dec): this is built **after launch**.
Release 1 is the launch promotion, written by hand from the workflow summary
(GitHub Release plus a short welcome note); the first automated release is the
first promotion after this ships, and its "previous release" is the launch
commit.
