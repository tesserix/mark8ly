# AI assisted setup, phase 1: shared onboard package — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Move the CLI's workbook reader, planner and apply into a stdlib-only Go module that both the CLI and (in phase 2) marketplace-api import, with no change to CLI behaviour or output.

**Architecture:** New module `github.com/mark8ly/onboard` at `packages/onboard`. The planner works on an exported, JSON-serialisable `Plan` (phase 2's AI returns this shape). Apply talks to the store through a `Caller` interface and reads images from an `fs.FS`; the CLI implements `Caller` over its existing HTTP client (keeping its rate-limit retry) and passes `os.DirFS(images)`.

**Tech Stack:** Go 1.26.12 (module directive; CLI is 1.27.5, API 1.26.12), stdlib only.

**Spec:** `docs/superpowers/specs/2026-12-27-ai-assisted-setup-design.md` (section "Phases", item 1; table "Existing pieces").

## Global Constraints

- `packages/onboard` imports the standard library only (the CLI is deliberately dependency-free).
- `packages/onboard/go.mod`: `module github.com/mark8ly/onboard`, `go 1.26.12`.
- CLI keeps building with `GOWORK=off`: `cli/go.mod` gets `require github.com/mark8ly/onboard v0.0.0-00010101000000-000000000000` and `replace github.com/mark8ly/onboard => ../packages/onboard` (same pattern as marketplace-api → platformauth).
- `mark8ly onboard check` and `mark8ly onboard apply` stdout, exit codes and error codes are unchanged (`invalid_workbook` exit 2, `usage` exit 2, `partial_failure` exit 1). Report keys stay `store_id`, `dry_run`, `steps`, `failed`, `warnings`; check keys stay `valid`, `counts`, `warnings`, `policy`, `products_with_images`.
- Apply order unchanged: warehouses, categories, products (with images), stock, discounts, storefront (return policy + branding in one `PUT branding`).
- No secrets, tokens or real store data in tests or fixtures (AGENTS.md).

## Review Focus

- A CLI user's `apply` output differs after the move (key renamed, step missing) → Task 4 test `TestApplyReportShapeUnchanged` pins the JSON keys and step names.
- A 429 from the API during apply no longer retries because retry moved with the code → Task 4 test `TestHTTPCallerRetriesRateLimit` (one 429 then 201: created 1, failed 0).
- A workbook Storefront value like `../../secret.png` reads outside the images folder → Task 3 test `TestStorefrontImageOutsideFolderIsSkipped` (skipped, never read).
- `--images` not given: apply must skip image work, not fail → Task 3 test `TestApplyWithoutImages` (`Options.Images == nil`: no upload calls, product step has no failures).
- A plan that went through JSON (phase 2's path) checks differently from one built from the workbook → Task 2 test `TestPlanJSONRoundTrip`.

---

## File Structure

| File | Responsibility |
|---|---|
| `packages/onboard/go.mod` | Module definition |
| `packages/onboard/errors.go` | `Error` type (code + message) replacing the CLI's `fail` inside the package |
| `packages/onboard/workbook.go` | XLSX reader (moved from `cli/internal/command/xlsx.go`) |
| `packages/onboard/plan.go` | Plan types and `BuildPlan`, `CrossCheck` (moved from `onboard_plan.go`) |
| `packages/onboard/apply.go` | `Caller`, `Options`, `Report`, `Apply` (moved from `onboard_apply.go`) |
| `packages/onboard/images.go` | `ProductImageFiles`, image read + type check over `fs.FS` |
| `packages/onboard/*_test.go` | Moved planner/apply tests + new tests below |
| `cli/internal/command/onboard_caller.go` | `httpCaller` implementing `onboard.Caller` with the existing retry |
| `cli/internal/command/onboard.go` | `onboardCheck`/`onboardApply` call the package |
| Deleted: `cli/internal/command/xlsx.go`, `onboard_plan.go`, `onboard_apply.go` | Moved |

---

### Task 1: Module, workbook reader and planner

**Files:**
- Create: `packages/onboard/go.mod`, `errors.go`, `workbook.go`, `plan.go`, `plan_test.go`
- Modify: `go.work` (add `./packages/onboard`)

**Interfaces:**
- Produces:
  - `type Error struct { Code, Message string }` with `func (e *Error) Error() string` returning `Message`.
  - `type Workbook struct` (unexported fields `order []string`, `sheets map[string][][]string`, as today).
  - `func OpenWorkbook(r io.ReaderAt, size int64) (*Workbook, error)` — rejects `size > 25 MB` with `&Error{"invalid_workbook", "workbook is larger than 25 MB"}`, invalid zip with `"this is not a valid .xlsx workbook"`; body is today's `openWorkbook`.
  - Exported plan types, fields as today, each with a snake_case `json` tag: `Issue{Sheet, Row, Message}`, `Category{Code, Name, Parent, Description, Image}`, `Variant{SKU, Barcode, Price, Compare, Cost, Weight, Opt1, Val1, Opt2, Val2}`, `Product{Code, Title, Description, Category, Status, Tags, Variants}`, `Warehouse{Name, Line1, Line2, City, Region, Postcode, Country, Contact, Phone}`, `StockLine{SKU, Warehouse, Qty}`, `Discount{Code, Type, Applies, Target, Value, MinPurchase, Starts, Ends, Limit}`, `StorefrontSetting{Field, Kind, Value}`, `Plan{Categories, Products, Warehouses, Stock, Discounts, Policy, Storefront, Issues, Warnings}`. `Issue` keeps its current tags (`sheet`, `row,omitempty`, `message`).
  - `func BuildPlan(wb *Workbook) *Plan` (today's `buildPlan`).
  - `func CrossCheck(p *Plan)` (today's `crossCheck`, exported; appends to `p.Issues`/`p.Warnings`).
  - `func (p *Plan) Counts() map[string]int` (today's `countsOf`, same keys: `categories`, `products`, `variants`, `warehouses`, `stock_rows`, `discounts`, `storefront_settings`).

- [ ] **Step 1: Create the module and move the code.** `git mv` is not possible across modules; copy `xlsx.go` → `workbook.go` and `onboard_plan.go` → `plan.go`, change `package command` to `package onboard`, rename types per Interfaces, replace every `fail(code, msg, n)` with `&Error{Code: code, Message: msg}`, drop `loadWorkbook` (file handling stays in the CLI). Add `./packages/onboard` to `go.work`.
- [ ] **Step 2: Move the planner tests.** Copy `TestExampleWorkbookIsValid`, `TestBlankTemplateIsValidAndEmpty`, `TestPlanRejectsBrokenReferences`, `TestExcelDateSerialsAndNumbers` into `plan_test.go` with `templates = "../../apps/admin/public/templates/assisted-onboarding/"` and a `loadTemplate` helper that opens the file and calls `OpenWorkbook` + `BuildPlan`.
- [ ] **Step 3: Run.** `cd packages/onboard && GOWORK=off go test -race ./... && go vet ./...` → PASS (4 tests).
- [ ] **Step 4: Commit.** `git add go.work packages/onboard && git commit -m "feat(onboard): shared workbook reader and planner package"`

### Task 2: Plan survives JSON

**Files:**
- Test: `packages/onboard/plan_test.go`

**Interfaces:**
- Consumes: `BuildPlan`, `CrossCheck`, `Plan` (Task 1).

- [ ] **Step 1: Write `TestPlanJSONRoundTrip`.** Build the example workbook's plan; clear `Issues` and `Warnings`; `json.Marshal` then `json.Unmarshal` into a new `Plan`; run `CrossCheck` on both; assert `reflect.DeepEqual(original, decoded)` and both have zero `Issues`. Second case: set `Products[0].Category = "missing"` before marshalling; assert decoded `CrossCheck` reports exactly the same issues as the original.
- [ ] **Step 2: Run** `GOWORK=off go test -run TestPlanJSONRoundTrip ./...`. If it fails, the cause is a missing/incorrect `json` tag; fix tags only.
- [ ] **Step 3: Commit.** `git commit -am "test(onboard): plan round-trips through JSON"`

### Task 3: Apply behind Caller and fs.FS

**Files:**
- Create: `packages/onboard/apply.go`, `images.go`, `apply_test.go`

**Interfaces:**
- Consumes: Task 1 types.
- Produces:
  - ```go
    type Caller interface {
        Call(ctx context.Context, method, rel string, body any) (json.RawMessage, error)
        UploadProductImage(ctx context.Context, productID, filename string, data []byte, contentType string, position int) error
        UploadBrandingAsset(ctx context.Context, kind, filename string, data []byte, contentType string) (string, error)
    }
    type Options struct { Images fs.FS; DryRun bool }
    type StepResult struct { Step string `json:"step"`; Created int `json:"created"`; Existing int `json:"already_there"`; Skipped []string `json:"skipped,omitempty"`; Failed []string `json:"failed,omitempty"` }
    type Report struct { DryRun bool; Steps []*StepResult; Failed int; Warnings []Issue }
    func Apply(ctx context.Context, c Caller, p *Plan, opt Options) Report
    func ProductImageFiles(images fs.FS, code string) []string
    ```
  - `rel` paths are exactly today's (`warehouses`, `categories`, `products`, `products/<id>`, `products/<id>/variants/<id>` for stock, `coupons`, `branding`, and list paths with `?page=`), relative to a store base the Caller owns.
- Rules:
  - `Apply` is today's `applier.run` with `a.call` → `c.Call`, no retry inside the package.
  - Image paths are slash-separated `fs.FS` paths (`products/<code>/<name>`, `brand/<v>`, `storefront/<v>`, `<v>`). `imagePath` uses `path.Clean` and rejects any value where `!fs.ValidPath(cleaned)`; `Options.Images == nil` means "no images" everywhere (same messages as today's `a.images == ""`).
  - Reading an image: `fs.ReadFile`, max 20 MiB, `http.DetectContentType` must be `image/png`, `image/jpeg` or `image/webp`; errors go into the step's `Failed` as today (`"image <code>/<name>: <msg>"`).
  - `ProductImageFiles` keeps today's numeric ordering and extension set.

- [ ] **Step 1: Write the tests in `apply_test.go`** with a `fakeCaller` that records `"METHOD rel"` strings and answers like today's `fakeStore` (port its switch; uploads append `"UPLOAD product <productID> <filename> <pos>"` / `"UPLOAD branding <kind> <filename>"`):
  - `TestApplyCreatesInOrderAndMergesHero` and `TestApplyIsIdempotentAndDryRunWritesNothing` — ported unchanged in assertions.
  - `TestProductImagesAreOrderedNumerically` — use `fstest.MapFS` with `products/p/{10,2,1}.jpg` → `["1.jpg","2.jpg","10.jpg"]`.
  - `TestProductBodyBuildsOptionsAndVariants` — ported.
  - `TestApplyWithoutImages` — example plan, `Options{}`: no `UPLOAD` calls; products step `Failed` empty; storefront `file` settings land in `Skipped`.
  - `TestStorefrontImageOutsideFolderIsSkipped` — plan with one `StorefrontSetting{Field:"logo_url", Kind:"file", Value:"../../secret.png"}`, `MapFS` containing `secret.png` at the root and nothing else: no `UPLOAD`, storefront `Skipped` has one entry starting `logo_url:`.
- [ ] **Step 2: Run** `GOWORK=off go test ./...` → FAIL (`Apply` undefined).
- [ ] **Step 3: Implement** `apply.go` and `images.go` per Interfaces and Rules by moving `onboard_apply.go` and the image helpers.
- [ ] **Step 4: Run** `GOWORK=off go test -race ./... && go vet ./...` → PASS.
- [ ] **Step 5: Commit.** `git commit -am "feat(onboard): apply through a Caller and fs.FS"`

### Task 4: CLI uses the package

**Files:**
- Create: `cli/internal/command/onboard_caller.go`, `cli/internal/command/onboard_caller_test.go`
- Modify: `cli/go.mod` (require + replace), `cli/internal/command/onboard.go`, `cli/internal/command/onboard_test.go` (keep only CLI-level tests)
- Delete: `cli/internal/command/xlsx.go`, `onboard_plan.go`, `onboard_apply.go`
- Modify: `.github/workflows/cli.yml` (add `"packages/onboard/**"` to both `paths` lists), `docs/assisted-onboarding.md` (one line under "Onboard from a workbook": the logic lives in `packages/onboard`, shared with marketplace-api)

**Interfaces:**
- Consumes: `onboard.OpenWorkbook`, `BuildPlan`, `Plan.Counts`, `ProductImageFiles`, `Apply`, `Caller`, `Options`, `Report`, `Error`.
- Produces: `type httpCaller struct { c *client; s session; base string }` implementing `onboard.Caller`:
  - `Call` = today's `applier.call` (JSON body, up to 4 attempts, backoff `attempt*attempt*2s`, retries only `rate_limited`, and `network_error` on GET).
  - `UploadProductImage` = today's `uploadImage` path minus the file read (takes bytes).
  - `UploadBrandingAsset` = `brandingAssetURL(ctx, c, s, kind, filename, data, contentType)`.
- `loadPlan` opens the file (same `usage`/size errors as today), calls `onboard.OpenWorkbook`, maps `*onboard.Error` to `fail(e.Code, e.Message, 2)`.
- `onboardApply` builds `report := map[string]any{"store_id": s.Store.ID, "dry_run": r.DryRun, "steps": r.Steps, "failed": r.Failed, "warnings": r.Warnings}`; images via `os.DirFS(abs)` when `--images` is set, else nil.

- [ ] **Step 1: Write the tests.**
  - `TestApplyReportShapeUnchanged` (in `onboard_test.go`, through today's `httptest` fake server and the real `httpCaller`): example workbook, apply, assert report keys are exactly `store_id, dry_run, steps, failed, warnings` and step names are exactly `warehouses, categories, products, stock, discounts, storefront` in that order.
  - `TestHTTPCallerRetriesRateLimit` (in `onboard_caller_test.go`): server answers the first `POST .../warehouses` with HTTP 429 (the client maps 429 to `rate_limited`, `client.go`) and the second with 201; call `Call` once; assert 2 requests seen and no error. Use a test-only backoff override if the 2 s wait makes the test slow: add `var retryDelay = func(attempt int) time.Duration { return time.Duration(attempt*attempt) * 2 * time.Second }` and set it to zero in the test.
- [ ] **Step 2: Run** `cd cli && GOWORK=off go test ./internal/command/...` → FAIL (no `httpCaller`).
- [ ] **Step 3: Implement** the caller, rewire `onboard.go`, delete the moved files, add require/replace to `cli/go.mod`.
- [ ] **Step 4: Regenerate the CLI contract** (it reads `cli/internal/command/*.go`): `python3 scripts/cli-contract/generate.py`, commit whatever it rewrites.
- [ ] **Step 5: Run everything.** `make cli-check cli-smoke cli-contract-check` and `cd packages/onboard && GOWORK=off go test -race ./...` → all PASS. Manual: `cd cli && go run ./cmd/mark8ly onboard check --file ../apps/admin/public/templates/assisted-onboarding/mark8ly-onboarding-example.xlsx` prints `"valid": true` with the same counts as on `main`.
- [ ] **Step 6: Commit and PR.** `git commit -am "refactor(cli): onboard uses the shared onboard package"`; before committing run `node --test scripts/credential-guard.test.mjs` and `git diff --cached | gitleaks stdin --redact`. Open the PR with `gh pr create`, squash auto-merge.

---

## Later phases (separate plans, written when phase 1 merges)

- **Phase 2, AI catalogue:** gateway client, SQS + Lambda jobs, request migration (one row per run, partial unique indexes), AI mapping to `onboard.Plan`, preview API, admin steps 1, 2, 4, emails, console states, dashboard entry, consent v2. marketplace-api adds the `onboard` require/replace and an in-process `Caller`.
- **Phase 3, Pages & SEO:** country notes, drafting call, step 3, Settings › Pages additions.
- **Phase 4, Mobile:** status card and "Email me the link".
