# Guided store setup — design

Date: 2026-12-13
Status: draft, awaiting owner approval
Build order: second. The homepage redesign (separate design) is built first.

## Why

Mark8ly is live and the first real owners are getting stuck straight after
sign-up. What we heard:

- One owner "didn't know what to do once set up". He phoned and asked for one
  product to be created for him so he could copy it to make the rest.
- The product screen has "too many fields, they don't know what to fill".
- The only way to get help today is to phone the founder. That works for
  friends and nobody else.
- Nobody has reached the payment or shipping steps yet.

The founder currently sets stores up for people by hand with the CLI. That
stays, but owners need a way to ask for it that isn't a phone call.

## Goals

1. A new owner always has exactly one obvious next thing to do.
2. A new store starts with a finished example product to copy from.
3. Adding a product needs a photo, a name and a price, and nothing else.
4. An owner can tick the setup steps they want done for them, hand over
   photos and notes, and send one request that reaches the founder.

## Non-goals

- An AI agent that fulfils requests. Fulfilment is manual for now. Requests
  are stored as separate items so an agent could read them later.
- Charging for, or limiting, the setup service. It is free for every store.
- Privacy, terms and shipping policy pages (separate design, built third).
- One-click payment connection and flat-rate shipping (separate design,
  built fourth).
- Any change to the CLI itself or to how the operator gains access to an
  owner's store.
- The onboarding wizard and the `/welcome` page in `apps/onboarding`.

## Anti-goals

- Payment, carrier or any other credentials travelling through a setup
  request. See AGENTS.md: credentials live in SSM only.
- Anything created on an owner's behalf going live without the owner
  pressing publish.
- A second ticketing system. Requests are platform tickets.

## What exists today

- `apps/admin/components/dashboard/SetupChecklist.tsx`: 10 steps in two
  phases, progress bar, a link per step. Polls
  `/api/admin/stores/[storeId]/setup-progress` every 30s
  (`lib/hooks/useSetupProgress.ts`).
- `services/marketplace-api/internal/handlers/admin/setupprogress.go`:
  `computeSetupChecklist` runs one `EXISTS` query per flag.
- `apps/admin/components/products/ProductForm.tsx`: a short create form
  (title, categories, price, stock) and a long edit form with sections
  Details, Pricing and inventory, Options, Shipping, Media, Personalisation.
  Photos can only be added after the product exists.
- `DuplicateProductButton.tsx` and `duplicateProductAction`: copy a product
  as a draft.
- `apps/admin/app/(admin)/support/platform`: files a ticket with the
  platform team through `filePlatformTicket` in `lib/api/tesserix.ts`.
  A ticket carries subject, description and priority only. It has no
  attachments and it lives in tesserix-home, not in this repo.
- Signed upload proxies for branding and product media under
  `apps/admin/app/api/admin/stores/[storeId]/`.
- `services/marketplace-api/internal/platform/onboarding/service.go`
  `Complete()`: where a new tenant and store are created.
- The CLI reaches any admin API route generically (`get`, `request`,
  `download`, `upload`, `import-products`).

## Design

### 1. Example product

Every new store gets one draft product, fully filled in: a photo, a name
beginning "Example:", a price in the store's currency, a description and a
stock count. The description itself tells the owner what to do: replace the
photo, name and price with your own, then publish, or delete it.

- One backend function creates it. `Complete()` calls it for new stores.
  The empty state of the products list (`ProductsListEmpty.tsx`) offers
  "Start from an example" which calls the same function, so stores that
  already exist can get one too.
- If creating the example fails during `Complete()`, sign-up still
  succeeds. Log it and carry on.
- It is a draft, so shoppers never see it.
- No "is example" column. The product is ordinary once created. *(My call.)*
- One generic example for all stores, not one per trade. *(My call.)*
- The duplicate button on the product page is relabelled
  "Make another like this" and placed where it is visible without
  scrolling. Behaviour is unchanged.

### 2. Checklist: one next step

The dashboard checklist keeps its data source and its 30s polling. What
changes is the presentation and one rule.

- The top of the checklist shows the **first incomplete step** as a single
  large button with one line of explanation. The full list sits folded
  below it, opened with "See all steps".
- The first product step becomes "Make the example product yours" and links
  straight to the product when the store has exactly one, otherwise to
  `/products`. With no "is example" flag, "exactly one product" is the test.
- `has_product` changes meaning from "any product exists" to "a published
  product exists", so the seeded draft does not tick the step by itself.
  *(My call. Side effect: an existing store that only has drafts will see
  this step un-tick. That is accurate, and affects very few stores today.)*
- Step order becomes: store created, store settings, first product, logo,
  theme, return policy, payments, shipping, custom domain, first sale.
  The 20% head start is kept.
- Each step the founder can do for the owner shows a "Do this for me" link
  to the request page (section 4) with that step pre-ticked.

No new checklist flags are added in this project.

### 3. Simpler product screen

The edit form is reordered, relabelled and partly folded. No field is
removed and no validation changes.

Always visible, in this order:

1. Photos (the current Media section)
2. Name
3. Price
4. Description
5. How many you have (stock)

Folded under "More options", closed by default, and open automatically if
any field inside holds a non-default value or a validation error:

- Categories
- Web address (currently "Handle")
- Stock code, optional (currently "SKU")
- Options and variants
- Parcel size and weight (currently "Shipping")
- Personalisation
- Tax

The create form stays as short as it is. After creating, the owner lands on
the edit form with Photos first, which is the step they were missing.
Adding photo upload to the create form itself is left out because uploads
need a product id; revisit only if owners still stall here.

### 4. "Do this for me" request

A new admin page, linked from the checklist, the product screen and the
Support menu.

**What the owner sees.** A list of things the team can set up, each with a
tick box. Ticking one reveals what is needed for it:

| Item | What the owner provides |
| --- | --- |
| Add my products | Photos, a spreadsheet or price list, a link to where they sell now, notes |
| Logo and theme | Logo file, colours, a shop they like the look of, notes |
| Return policy | Notes on what they offer |
| SEO basics | Notes, or nothing |
| Something else | Notes |

Payments, shipping carrier and custom domain are listed but cannot be
ticked. Each says the owner has to do it themselves and links to the
settings page. The page carries a plain warning not to type passwords or
payment keys into any box.

Above the send button is the promise of when to expect a reply (see
"Decisions from the owner").

**What happens on send.**

1. Files go to private storage under the store's own prefix, through a new
   signed-upload route modelled on the branding one. Allowed types: images,
   CSV, XLSX, PDF. Limits: 40 files per request, 10 MB each. Both are
   enforced on the server. *(Limits are my call.)*
2. A `setup_requests` row is saved: store, tenant, who sent it, the ticked
   items with their notes and file keys as JSON, and the ticket number.
3. A platform ticket is filed through the existing `filePlatformTicket`,
   with subject "Setup request: <store name>" and a description that lists
   the ticked items, the notes, the number of files, the store slug and the
   request id. File contents and file links do not go in the ticket.
4. If the ticket cannot be filed, the request is not saved and the owner
   sees the error and keeps what they typed.

**What the owner sees afterwards.** The request page shows the open request
and its status, read from the ticket (`listMyPlatformTickets`, matched on
ticket number). Checklist steps covered by an open request show
"Requested, we're on it" beside the step. One open request per store at a
time; to add to it, the owner replies on the ticket, which the platform
support page already supports.

**What the founder does.** Picks up the ticket, reads the request and
downloads its files with the existing CLI through new read routes for
setup requests, does the work with the CLI as today, and resolves the
ticket. Products created for an owner are created as drafts. The owner
reviews and publishes.

Assumption: the existing operator access to an owner's store through the
CLI covers the new read routes without change.

## Constraints

- New admin routes must be added to `route-manifest.json`,
  `admin-conformance.json` and pass `route_parity_test.go`.
- New routes are tenant- and store-scoped like their neighbours, and
  respect `lib/auth/page-access.ts`. Only owners and admins can send a
  request. *(My call.)*
- Request notes are user content. Keep them out of logs (PII leak guard).
- Uploaded files are private. Reads are signed and short-lived.
- Copy follows the existing admin voice: plain words, no jargon.

## Left to the builder

- Where the example product's photo is stored and how it is attached at
  seed time.
- The fold component for "More options" and "See all steps". Use whatever
  the admin already uses for collapsing sections.
- The exact route paths and the `setup_requests` column types.
- Page layout and copy, within the constraints above.

## Tests

- Seeding: a new store has one draft example product; a seeding failure
  does not fail sign-up.
- `has_product` is false with only drafts and true with one published
  product.
- The checklist leads with the first incomplete step.
- "More options" opens when a folded field has a value or an error.
- Request: rejects disallowed file types and over-limit uploads on the
  server; refuses a second open request; saves nothing if the ticket fails;
  the ticket description contains no file links.

## Decisions from the owner (2026-12-13)

**Turnaround promise.** One working day, set by the owner. The page says:
"We'll start within one working day and message you here when it's done."
*(Reading it as a promise to start, not to finish, is my call: a
40-product store and a logo upload are not the same job.)*

**Telling the team.** Every new request posts to a Slack channel: store
name, the ticked items, the number of files and the ticket number. No
notes, no file links, no owner email. It uses a Slack incoming webhook.
The webhook URL is a credential, so it is stored under the secret rules
for the branch being deployed (AGENTS.md) and never in source or plain
environment variables. If the Slack post fails, the request still
succeeds; log the failure.

**Telling the owner.** A request has three states the owner can see:

| State | Dashboard and request page say |
| --- | --- |
| Requested | "We've got your request." |
| In progress | "The Mark8ly team is working on your store." |
| Done | "Your store is ready to review." with a link to the draft products or changed settings |

The "in progress" line shows as a banner at the top of the dashboard, so
the owner sees it without looking for it. The owner gets one email when the
request is done, sent with the email sender the platform already uses for
the welcome email.

The owner accepted three states for now but expected more detail. A later
step is per-item progress ("Products: done, Theme: in progress"). The
request already stores its items separately, so that needs no rework. It is
not built in this project.

The state is read from the platform ticket if tesserix-home tickets have an
in-progress status. That was not checked. If they do not, the state is a
column on `setup_requests` that the founder sets from the CLI through one
new route. The builder checks which applies before building.

## Open questions

None.
