# AI assisted setup: design

Date: 27 Dec 2026. Status: approved direction (owner), design for review. Clickable mock: `2026-12-27-ai-assisted-setup-mock/index.html` (flow) and `screens.html` (dashboard, mobile, email, storefront, Google, Pages, console).

## Why

Assisted setup today (`docs/assisted-onboarding.md`) asks a seller to fill an 8-tab Excel template and lay out an images folder exactly as specified, then waits for Mark8ly staff to accept the request, run `mark8ly onboard apply`, send it for review and go through up to two change rounds. Sellers find the template hard; staff time is the bottleneck and it does not scale past a handful of stores a week.

The owner wants it simpler and automated through the Tesserix AI gateway (`https://agentgateway.tesserix.app`), and extended to the parts sellers struggle with after the catalogue: policies, footer pages and SEO.

Success: a seller with an existing shop (Shopify, Etsy, WooCommerce, Square, or their own spreadsheet) goes from upload to a working catalogue, pages and SEO in one sitting, without Mark8ly staff. Staff only handle "ask a person" requests and runs that fail.

## Goals

1. Accept what sellers already have: any CSV/XLSX layout (platform exports, price lists, our template), photos in any folder layout, optional policy documents (PDF, Word), optional old website URL.
2. AI maps the data into the Mark8ly catalogue: categories, products with variants and options, warehouses, stock per warehouse, discounts.
3. The seller sees everything before anything is created, fixes or skips what needs attention, and sees what was not imported and why.
4. AI drafts store pages (returns and refunds, shipping, privacy, terms of sale, about, FAQ; contact from store details with no AI), footer links to them, and SEO (store title and description, product search titles and descriptions, image alt text). The seller approves or skips each page.
5. One Create button builds it all, safely re-runnable.
6. A dashboard entry point for new stores, plus a status card in the merchant mobile app.
7. "Ask a person" stays available as a fallback, using today's staff flow.

## Non-goals

- Payments and shipping setup. Sellers still connect those themselves; the flow ends by pointing at them.
- Sending photos to AI. Photos are matched to products by file and folder name.
- Generating product photos, descriptions from scratch, or prices. The AI maps and tidies; it never invents a price, SKU, stock level or discount.
- Importing customers, orders, reviews or discount usage history.
- Custom CSS, homepage content blocks, themes (out of this flow; Storefront workbook fields already cover logo, colours, fonts, hero).

## Anti-goals (would make this a failure even if it works)

- Anything created in a seller's store that the seller did not see in the preview.
- A policy page published without the seller's approval, or presented as legal advice.
- Seller data, payment data or customer data sent to the AI.
- A seller stuck with no way forward (AI fails, file unreadable) and no route to a person.
- A second, divergent import path: the CLI and the web flow must apply the same rules.

## Constraints

- **Code freeze.** Main is frozen for launch (from 21 Dec 2026). This is post-launch work. Before then, today's assisted setup must keep working in production (#1439), because the merchant app's "Ask us to set it up" link opens it and App Review may tap it.
- **Admin UI patterns.** Use the existing components and tokens: `AdminPage` (eyebrow, serif title, description), `StatusBadge` tones, the products-list table styling, the assisted-setup progress row (✓ ● ○), `UploadProgress`, `useConfirm`, the `@repo/ui` Mark8ly tokens. **No native `<select>` anywhere**: every picker (category, footer column, warehouse, "match photo to product") uses the shared `Select` from `@tesserix/web` (`Select`, `SelectTrigger`, `SelectValue`, `SelectContent`, `SelectItem`), as #1589 and #1637 did.
- **Mobile app.** No prices, plans or purchase links (App Review 3.1.1 / 3.1.3). The app shows status and emails the seller a link; uploading and reviewing happen on the web.
- **Credentials.** Follow `AGENTS.md`: the gateway client secret lives in AWS Secrets Manager, is read by name, never logged or put in env files committed to Git.
- **Lambda environment size.** MarketplaceAdmin's environment is close to the 4 KB limit; new settings go through SSM/Secrets Manager names, not inline values.

## Existing pieces this builds on

| Piece | Where | Reuse |
|---|---|---|
| Upload to private bucket, path checks, consent record, retention worker | `internal/assistedonboarding`, `AssistedSetupClient.tsx`, migrations 208–210 | Keep. Loosen path rules to allow any folder layout under `images/` and `docs/*.pdf|docx`. |
| Workbook parser, planner and cross-checks | `cli/internal/command/onboard_plan.go` | Move into a shared Go package the API and CLI both import (repo has `go.work`). |
| Apply (warehouses → categories → products → images → stock → discounts → policy/branding), idempotent, rate-limit aware | `cli/internal/command/onboard_apply.go` | Same shared package. |
| Field list and API mapping | `apps/admin/public/templates/assisted-onboarding/workbook-fields.json` | Source for the AI response schema. |
| Store pages (slug, title, markdown body, SEO title/description, published, sort order) | `internal/page`, admin `settings/pages` | Pages step writes here. No new table. |
| Footer sections (label, items of kind `page` or `url`) | `branding.FooterSection` | Pages step adds links here. |
| Product SEO title/description; media alt | `product/models.go`, `AdminMediaResponse.Alt` | SEO step writes here. |
| Store SEO title template and default description | `branding` (`seo_title_template`, `seo_default_description`) | SEO step writes here. |
| Sitemap, robots, product JSON-LD | `apps/storefront/app/sitemap.ts`, `StructuredData.tsx` | Already there; no work. |
| Merchant emails ("ready for review") | `internal/merchantmail/assisted_setup.go` | Add "ready to check" and "store is set up". |
| Staff console queue | tesserix console › Mark8ly › Onboarding assistance | Keep for "ask a person"; add AI run state. |
| Gateway client pattern (client credentials, scope `agentgateway/invoke`, token cache, `vertex-chat` with JSON schema) | `roamie/services/api/src/gateway.rs` | Port the pattern to Go. |

## The flow (seller)

Shown in the mock. Page: **Support › Assisted setup** (same route, `/support/assisted-setup`), retitled "Set up your store from your files". Progress row: Upload your files · Check what we found · Pages & SEO · Create your store.

### 1. Upload

- One drop area for files and folders. Shows each file with what was recognised ("Recognised: Shopify", "Will be read by AI", photos "stay on our servers, not sent to AI").
- Optional "About your business": old site URL, returns rule in their words, a short description. Optional policy documents.
- Retention notice (existing component) and consent. Consent v2 adds: files are read with AI (Google Gemini through Mark8ly's AI gateway, processed in India); only product and business text is sent; payments, shipping and customer data are never sent; the gateway does not keep the content (it records only usage: model, token counts, cost). Source for the last point: tesserix-home ADR-0056 and platform-api migration 0030 (prompts and completions are not stored; the gateway also masks emails and phone numbers).
- "Prefer a person? Ask our team instead" leads to today's staff flow with the same files.
- Limits: 20 MB of data files, 500 products, 15 MB per image (today's), 3 AI runs per store per day.

### 1b. Reading

Progress list while the API works; the seller can leave and gets a "ready to check" email. Typical time under a minute.

### 2. Check what we found

- Totals: categories, products and variants, warehouses, discounts, "need your attention".
- Tabs: **Products** (rows needing attention first, with inline fixes), **Categories** (tree, with AI tidy-ups labelled, e.g. merged "Hat" + "Hats", renamed "Homewares" → "Home"), **Stock** (per variant per warehouse, says which source it trusted), **Warehouses** (address checked), **Discounts** (flags ones that need shipping first), **Not imported** (what was left out and why: gift cards, unmapped columns, unmatched photos with "Match by hand").
- Inline fixes: price input, category picker (shared `Select`), add photo, skip. Next is enabled when no row needs attention (fixed or skipped).

### 3. Pages & SEO

- Pages table: Returns & refunds, Shipping, Privacy, Terms of sale, About us, FAQ (AI drafts), Contact (store details, no AI). Each opens an editor with "Rewrite" and "Looks good". Notice: "a starting point, not legal advice. Read it yourself or ask your lawyer to check it before you approve." Create is enabled when every page is approved or skipped; "Skip pages for now" skips all.
- SEO: Google preview of the home page; per product search title (≤ 60), description (≤ 155), image alt text. Editable inline.
- **Returns** is not a store page: the approved returns draft is written to `branding.return_policy`, which the storefront already serves at `/policies/returns` and `Footer.tsx` already links. No second returns page or link. Shipping, Privacy, Terms, About and FAQ are store pages (`/pages/<slug>`) linked through footer sections.
- If the store already has a page with the same slug (or a non-empty `return_policy`), the draft is shown against it and Create does not overwrite unless the seller picks "Replace".

### 4. Create

Progress list, then "Your catalogue is ready" with counts, skipped items, and next steps (payments, shipping). Email "Your store is set up". Files follow existing retention (30 days kept, 30 archived, then deleted).

## Around the flow

- **Dashboard (new store, no products):** banner "Already selling somewhere? Bring it all over in minutes" with "Set up from your files"; setup checklist first item "Add products (or set up from files)"; side cards "Add a product" and "Ask a person".
- **Merchant mobile app:** empty Products screen offers "Email me the link"; Home shows a status card while a run is open ("Step 2 of 4, continue on a computer"). No prices or plans.
- **Settings › Pages:** shows source ("AI draft, approved" / "by you"), "Draft a page with AI" for one page, and a warning when a page refers to something not set up yet (e.g. shipping page before shipping exists). An SEO card shows coverage and "Write SEO for products missing it". These later-use actions are phase 3.
- **Staff console:** queue shows "ask a person" requests plus AI runs that are stuck (nothing readable), abandoned at step 2 (reminder sent), or had Create failures. Counters: AI setups this week, completed without staff, asked for a person, AI cost (from the console's AI usage ledger, service `mark8ly-api`). Slack (#mark8ly-supports) only for "ask a person", stuck and Create failed.

## How it works (system)

1. **Upload** uses today's signed PUT to the private bucket and `CompleteUpload`.
2. **Read** (marketplace-api, admin mode, async job): parse every CSV/XLSX into sheets of header + rows (the CLI's dependency-free reader). Extract text from PDF/DOCX policy documents. Fetch the old site's home, about, shipping, returns and FAQ pages server-side (see guards).
3. **Map** with the gateway: `POST /v1/chat/completions`, model `vertex-chat`, `response_format: json_schema` built from `workbook-fields.json`. The model returns a plan in the same shape the CLI planner produces from our workbook, plus per-value provenance (sheet, row, column) and a note for every tidy-up. Large files are chunked by product group; categories and warehouses are mapped first and passed to later chunks.
4. **Check**: the shared planner's cross-checks run on the AI plan exactly as on a workbook. Problems become "needs attention" rows; unmapped data becomes "Not imported". AI output is untrusted input: types, lengths, enum values, money format and references are all re-validated server side.
5. **Photos**: matched in code by file and folder name to product handle, SKU or title slug. Unmatched photos go to "Not imported".
6. **Pages & SEO** with the gateway, second call: input is the seller's answers, extracted policy text, old-site text, store country and the checked catalogue plan. Policy pages are drafted by the model from the seller's own rules and documents plus a short list of the store country's consumer-law points held in code (e.g. AU: Australian Consumer Law guarantees; UK: 14-day cancellation; US: no federal returns right, state notes). There are no lawyer-reviewed Mark8ly templates (owner decision, 27 Dec 2026): the store owner reviews each page themselves or has their own lawyer check it. Output: pages (slug, title, markdown body), footer sections, store SEO, product SEO, image alt. Length limits enforced server side.
7. **Preview state** is stored on the request (plan JSON, seller edits, skips, page approvals) so the seller can leave and return.
8. **Create**: the shared apply runs server side with the seller's store context, through the same service layer as the admin API (same validation and audit), in the CLI's order, then pages, footer sections, SEO and alt text. Idempotent: existing warehouses (name), categories (slug), products (code), discounts (code), pages (slug, unless "Replace") are skipped. Failures are listed; re-run retries only what is missing.
9. **Audit**: `assisted_onboarding.ai_mapped`, `.ai_pages_drafted`, `.created` (counts only, no content). Gateway usage is logged by the gateway under actor `mark8ly-api-<stage>`.

### State machine

*Builder's call, recorded here:* one request row per run. Migration drops the unique index on `store_id` (migration 208) and adds two partial unique indexes: one open request per store (`status` not in `completed`, `failed`, `abandoned`, or archived), and one staff request per store (`kind = 'staff'`), so "once per store" still holds for staff. Each row keeps its own files, plan, consent and retention clock; nothing is overwritten. A seller who finished an AI run can still ask a person once.

Add to the request: `kind` (`ai` | `staff`) and AI states `reading` → `ready_to_check` → `creating` → `completed`, with `failed` (unreadable / gateway error, retryable) and `abandoned` (no activity 7 days; files follow draft retention). Staff requests keep today's states. Switching to "ask a person" from any AI state converts the request to `staff` and `requested`, keeping files and consent. AI runs can repeat (rate limited, each a new row once the previous one is closed); a run after completion only adds what is missing.

### Where the work runs

*Builder's call, recorded here:* Read, Map, Draft and Create do not run in the HTTP Lambdas (30 s timeout) or on the shared Backend worker (one small task that runs every cron). They run on a new SQS queue with a Lambda consumer: 15-minute timeout, reserved concurrency 2, one message per stage (`read`, `map`, `draft`, `create`) carrying only the request ID. State lives on the request row, so a retried message resumes; Create is idempotent by design. Dead-letter queue after 3 attempts sets the request to `failed` and posts to Slack; the DLQ joins the existing alarms (`infra/aws/scripts/log-alarms.mjs` pattern). Runs over 15 minutes are split by chunk (one message per product chunk for Map and Create).

### Gateway access

- New machine client on the platform Cognito pool (`tesserix-platform-agents`) for mark8ly production and development, scope `agentgateway/invoke`. Client ID and secret in Secrets Manager (`/mark8ly/<stage>/ai-gateway/client`), read by name.
- `vertex-chat` on the Mumbai gateway routes to Vertex in `asia-south1` (per `roamie/docs/ai-development.md`); the gateway logs `inputTokens`, `outputTokens` and `estimatedUsd` per actor in `/ecs/agentgateway-mumbai`, which feeds the console's cost counter. The gateway stores no prompts or completions (ADR-0056); per-service usage and cost are in the Tesserix console's AI usage view, so the Onboarding assistance cost counter reads from there rather than CloudWatch. The machine clients are provisioned through the Tesserix console / platform account (owner).
- Go client: token cache with expiry margin, 5 s token timeout, request timeout per call, one retry only where the gateway allows it (policy and quota denials are not retried). Feature flag `AI_SETUP_ENABLED` per stage; startup fails if enabled without credentials; no direct provider fallback.

## Guards

- **Data sent to AI:** spreadsheet cells, extracted policy text, old-site text, store name and country. Never photos, customer data, payment or shipping credentials, owner contact details beyond store email/phone for the Contact page (and Contact uses no AI).
- **Old-site fetch:** https only, public IPs only (block private, link-local and metadata ranges after DNS resolution), 5 pages max, 1 MB per page, 10 s total, text only.
- **Prompt injection:** spreadsheet and site text are data inside the prompt; the model's output is only ever a schema-validated plan, never an instruction the server acts on. No tool calls.
- **Cost:** caps above; per-run token budget; cost shown in the console from gateway usage.
- **Copy:** pages carry "AI draft" until approved; the editor states they are a starting point, not legal advice.

## Phases (post-launch)

1. **Shared planner and apply.** Move CLI planner and apply into a shared package with a client interface (HTTP for the CLI, in-process for the API). CLI behaviour unchanged; its tests move with it.
2. **AI catalogue.** Gateway client, read and map, preview state, steps 1, 2 and 4 in admin, emails, console states, dashboard entry, consent v2. Pages & SEO step hidden.
3. **Pages & SEO.** Country consumer-law notes in code, drafting call, step 3, Settings › Pages additions, SEO card.
4. **Mobile.** Status card and "Email me the link" in the merchant app (ships with a store build).

Before phase 2 goes live: prod smoke test with a real Shopify export on a test store; check gateway cost per run against the caps.

## Calls left to the builder

- Exact chunk size, prompt wording and token budgets.
- How PDF/DOCX text extraction is done (library choice), as long as it stays server side.
- Shape of the stored preview JSON and edit overlay.
- Whether "Rewrite" takes an optional instruction ("shorter", "friendlier").
- Retry and backoff details for gateway calls within the rules above.
