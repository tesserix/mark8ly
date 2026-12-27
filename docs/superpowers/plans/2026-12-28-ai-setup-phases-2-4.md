# AI assisted setup, phases 2–4: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task by task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A seller uploads the files they already have, AI maps them into a checked catalogue preview, AI drafts store pages and SEO, and one Create builds it all. The seller can also follow progress from the merchant app.

**Architecture:**
- **Gateway client and jobs:** marketplace-api gets a Go client for the Tesserix agent gateway (`internal/aigateway`) and an AI run pipeline in `internal/aisetup`: read → map → check → draft → create. The run lives on the existing `assisted_onboarding_requests` row (`kind = 'ai'`). Stages run through a `Jobs` interface: in-process locally, SQS + Lambda when deployed.
- **Validation:** AI output is untrusted. Each plan is turned back into template sheets and re-planned with `onboard.BuildPlan`, so the AI path and the CLI apply exactly the same rules.
- **Create:** runs `onboard.Apply` through an in-process `Caller` that sends requests through the admin API router, so validation and audit are the same as for a person using the admin.

**Tech stack:** Go 1.26 (stdlib, gin, gorm), Postgres migrations, Next.js admin (`@repo/ui`, `@tesserix/web` Select), Expo merchant app.

**Spec:** `docs/superpowers/specs/2026-12-27-ai-assisted-setup-design.md`

## Global constraints

- **No native `<select>`:** every picker uses `Select`/`SelectTrigger`/`SelectValue`/`SelectContent`/`SelectItem` from `@tesserix/web`.
- **Credentials:** gateway client credentials are read by Secrets Manager name (`/mark8ly/<stage>/ai-gateway/client`); never logged, never in committed env files. Locally they are read from a file outside Git.
- **Feature flag:** `AI_SETUP_ENABLED` per stage. Startup fails if it is enabled without credentials. There is no direct provider fallback.
- **Limits:** 20 MB of data files, 500 products, 15 MB per image, 3 AI runs per store per day.
- **Data sent to AI:** spreadsheet cells, extracted policy text, old-site text, store name and country. Never photos, customer data or credentials.
- **No invented values:** the AI never invents a price, SKU, stock level or discount. Every product carries `source {sheet,row}`, and its prices and SKUs must appear in that row.
- **Legal copy:** pages carry "AI draft" until approved. The editor says they are a starting point, not legal advice.
- **Old-site fetch:** https only, public IPs only (checked after DNS), 5 pages, 1 MB per page, 10 s total, text only.
- **Mobile:** no prices, plans or purchase links.
- **Staff flow:** today's staff flow keeps working, and "Ask a person" converts an AI run to it.

## Review focus

1. **AI output that is malformed, too long, or references things that don't exist.** It must become "needs attention" or "Not imported", never a crash or a write. Pinned by `TestMapRejectsInventedPrice` and `TestValidateCatchesBadAIPlan`.
2. **Re-running Create after a partial failure, or calling Create twice at once.** Only the missing items are created, and the state change is guarded. Pinned by `TestCreateTwiceIsIdempotent`.
3. **Old-site URL pointing at a private or metadata address, including after a redirect.** It must be refused. Pinned by `TestFetchBlocksPrivateAddresses`.
4. **A store that already has a page with the same slug, or a non-empty return policy.** Nothing is overwritten unless the seller picks "Replace". Pinned by `TestApplyPagesKeepsExisting`.
5. **A request from another tenant or store.** The run is not found. Pinned by `TestAIRunScopedToStore`.

---

## Phase 2: AI catalogue

### Task 1: plan ⇄ sheets and full validation (`packages/onboard`)
- Produces `(*Workbook).Sheets() map[string][][]string`, `ReadSheets(name string, data []byte) (map[string][][]string, error)` (.csv and .xlsx), `(Plan) Sheets() map[string][][]string` (template headers) and `Validate(p Plan) Plan` (= `BuildPlan` over `p.Sheets()`).
- Tests: `TestPlanSheetsRoundTrip` (example workbook → plan → sheets → plan is equal), `TestValidateCatchesBadAIPlan` (product with no variants, bad price, unknown category → issues, no panic), `TestReadSheetsCSV`.

### Task 2: migration 000219 and request model
- Drop `assisted_onboarding_requests_store_uniq`. Add these columns:
  - `kind text not null default 'staff'`, checked to be `ai` or `staff`
  - `plan jsonb`, `report jsonb`, `notes jsonb`
  - `run_error text not null default ''`, `last_activity_at timestamptz`
- Statuses add `reading`, `ready_to_check`, `creating`, `failed` and `abandoned`.
- Partial unique indexes:
  - one open request per store: status not in completed, failed or abandoned, and `archived_at`/`purged_at` are null
  - one staff request per store: `kind = 'staff'`, excluding drafts
- Existing drafts become `kind = 'ai'`.
- Repository changes:
  - `GetByStore` returns the open request, otherwise the newest one.
  - `GetOrCreateDraft` inserts a new draft when there is no open request.
  - `Submit` sets `kind = 'staff'`.
- Tests: integration `TestOneOpenRequestPerStore`, and the existing repository tests stay green.

### Task 3: gateway client (`internal/aigateway`)
- `New(cfg Config) *Client`, where `Config{BaseURL, TokenURL, ClientID, ClientSecret, Scope, Model string; HTTP *http.Client}`.
- `(*Client) JSON(ctx, system, user string, schemaName string, schema map[string]any, out any) (Usage, error)`.
- Token cache with a 60 s margin; 5 s token timeout; 90 s per call; one retry on 502, 503 or 504 only.
- Tests: `TestTokenCachedUntilExpiry`, `TestRetriesOnceOn503`, `TestNoRetryOnPolicyDenied` (403).

### Task 4: map, provenance, photos (`internal/aisetup`)
- `Map(ctx, ai JSONer, sheets map[string]map[string][][]string, store StoreInfo) (Result, error)`.
- `Result{Plan onboard.Plan; Sources map[string]Source; Notes []string; NotImported []Skipped}`.
- Rows are chunked 60 per call; the categories and warehouses found so far are passed into later calls; results merge by code.
- `verifyProvenance`: a product whose price or SKU is not in its source row moves to `NotImported`.
- `MatchPhotos(paths []string, p onboard.Plan) (map[string][]string, []string)`: matches photos on file or folder name against product code, SKU or title slug.
- Tests: `TestMapMergesChunks`, `TestMapRejectsInventedPrice`, `TestMatchPhotos`.

### Task 5: run pipeline, jobs, in-process caller
- `Runner` with `Start(ctx, tenantID, storeID, userID string, consent bool, about About) (*Request, error)`, `Read(ctx, id)` (read and map), `SavePlan(ctx, tenantID, storeID string, p onboard.Plan) error`, `Create(ctx, tenantID, storeID string) error` and `AskPerson`.
- The state machine is guarded with conditional updates.
- `Jobs` interface `Enqueue(ctx, stage, requestID string) error` with an in-process implementation.
- `routerCaller` implements `onboard.Caller` over the admin `http.Handler`, with the internal headers.
- Photos come from the private bucket through an `fs.FS` laid out as `products/<code>/<n>.<ext>`.
- Tests: `TestCreateTwiceIsIdempotent`, `TestAIRunScopedToStore`, `TestStartRateLimited` (fourth run in a day is refused).

### Task 6: admin API routes, emails, Slack, retention
- `POST ai/start`, `PUT ai/plan`, `POST ai/create`, `POST ai/ask-person`.
- `GET` returns `ai_enabled`, `plan`, `report`, `notes`.
- Consent version `2026-12-ai`.
- Mailer kinds `ready_to_check` and `setup_done`. Slack only for ask-a-person, stuck and Create failed.
- Retention marks AI runs `abandoned` after 7 idle days.
- Tests: handler tests for each route, plus the mailer kinds.

### Task 7: admin UI (steps 1, 2, 4) and dashboard entry
- `AssistedSetupClient` shows the AI flow when `ai_enabled`, and today's staff flow otherwise.
- New components: `AISetupUpload`, `AISetupCheck` (Products, Categories, Stock, Warehouses, Discounts and Not imported tabs; inline price, category `Select` and skip), `AISetupCreate`.
- New dashboard banner `SetupFromFilesBanner` for stores with no products.
- Tests: vitest for step rendering and skipping a row, and that no native `select` renders.

## Phase 3: Pages & SEO

### Task 8: inputs (old site, documents) and country notes
- `FetchSite(ctx, url string) ([]Page, error)` with the guards above.
- `ExtractText(name string, data []byte) (string, error)` for .docx, .txt and .md, plus .pdf text streams (best effort).
- `countrynotes.For(country string) []string` for AU, UK/GB, US, IN, NZ, CA, IE and the EU, with a general fallback.
- Tests: `TestFetchBlocksPrivateAddresses`, `TestExtractDocx`, `TestCountryNotes`.

### Task 9: drafting and apply
- `Draft(ctx, ai, in DraftInput) (Drafts, error)`. `Drafts` holds pages (slug, title, body), footer, store SEO, product SEO and alt text, with lengths enforced: title ≤ 60, description ≤ 155.
- Contact is built from store details without AI.
- `ApplyPages`:
  - writes returns to `branding.return_policy` and the other pages to `internal/page`;
  - adds a footer section;
  - writes store SEO to branding, product SEO and media alt;
  - skips existing items unless "Replace" is set.
- Tests: `TestApplyPagesKeepsExisting`, `TestDraftLengthsEnforced`.

### Task 10: step 3 UI and Settings › Pages
- Step 3 lists pages with an editor offering "Rewrite" and "Looks good", the legal notice, and Skip.
- SEO table with a Google preview.
- Settings › Pages: source label, "Draft a page with AI", and an SEO card with "Write SEO for products missing it".

## Phase 4: Mobile

### Task 11: merchant app status card and "Email me the link"
- API `POST ai/email-link` sends the seller the setup link.
- Merchant app: a Home status card while a run is open, and the empty Products screen offers "Email me the link". No prices.

## Deployment (not done locally)

- SQS queue, DLQ and Lambda consumer in `sst.config.ts`, plus a DLQ alarm.
- Gateway machine client provisioned in the Tesserix console.
- Staff console states in the console repo.
- Production smoke test with a real Shopify export.
