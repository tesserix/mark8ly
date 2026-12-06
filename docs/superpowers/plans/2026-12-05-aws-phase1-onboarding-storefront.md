# AWS Phase 1: onboarding, storefront and S3 media — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Onboarding at `dev.mark8ly.com` and the storefront at `{slug}.dev.mark8ly.com` run on AWS
against development's prod-copy data, with media served from S3 at `cdn.dev.mark8ly.com`.

**Architecture:** Both Next.js apps deploy with SST's `Nextjs` component (OpenNext on Lambda behind
CloudFront). Their servers call the existing IAM-only API function URLs directly, signing each
request with SigV4 through a fetch wrapper installed at startup; secrets reach them from SSM through
the same `SSM_ENV` convention the Go services use. marketplace-api gains an S3 media store selected
by config; GCS stays the default so GKE prod is unchanged.

**Tech Stack:** SST 4.17.2 (Pulumi), OpenNext `@opennextjs/aws` 3.10.4, Next.js 16.4.5, `aws4fetch`,
Go 1.x with `aws-sdk-go-v2` (`service/s3`), Terraform (aws-foundation), Route 53, ACM, CloudFront, S3.

**Spec:** `docs/superpowers/specs/2026-12-05-aws-frontends-signin-design.md` (Phase 1 only).

## Global Constraints

- Secrets: SSM SecureString under `/mark8ly/<stage>/`, one `ssm:GetParameter` grant per name, no wildcard over `/mark8ly/*`; never plain-text Lambda env vars, never on a command line (`/AGENTS.md`).
- GKE prod keeps working: every behaviour change is off unless its new env var is set; the `aws` branch must still pass `npm test`/`go test ./...` for every touched package.
- Development never touches prod: only the four NS records go into Cloudflare's `mark8ly.com` zone; nothing writes to GCS; no email provider is configured.
- No new always-on compute. Route 53 hosted zone is the only new fixed cost.
- `sst diff` / `terraform plan` is shown to the owner and approved before every deploy/apply.
- Development hosts: onboarding `dev.mark8ly.com`, storefront `{slug}.dev.mark8ly.com`, media `cdn.dev.mark8ly.com`.
- OpenNext pinned to `3.10.4` (peer range `>=16.2.3` covers Next 16.4.5).
- Commits are local on branch `aws`, no AI attribution, and only once the owner has said to commit.

## Review Focus

1. A host under `dev.mark8ly.com` that is *also* a valid prod-shaped host (`admin.dev.mark8ly.com`, `www.dev.mark8ly.com`, `dev.mark8ly.com` itself) must not be read as a store named `admin`/`www`/`dev` — Task 2 tests pin each.
2. A request from the Next.js server with a body (server action POST to the API) must still verify at the function URL: SigV4 needs the body hash — Task 4 test `signs POST bodies` pins it.
3. A fetch to any host *other* than the two API hosts (Stripe, Geoapify, image fetches in the watermark route) must leave headers untouched — Task 4 test `leaves other hosts alone`.
4. An SSM parameter that is missing must stop the server at start with the parameter name, not serve with an empty secret — Task 4 test `missing parameter throws`.
5. Rewriting media URLs must not touch URLs that are not ours (a merchant's external image link) and must be repeatable — Task 8 checks counts before/after and a second run changes 0 rows.

---

### Task 1: `dev.mark8ly.com` hosted zone (aws-foundation)

The zone lives in aws-foundation, not the SST app, because development is torn down and brought up
on demand and the NS delegation must stay stable.

**Files:**
- Modify: `/Users/mayu/Projects/tesserix-aws/aws-foundation/accounts/main.tf` (add after the development network module)

**Interfaces:**
- Produces: Route 53 public zone `dev.mark8ly.com` in account 737498657979; output `development_dns_name_servers` (list of 4); SST looks the zone up by name (`aws.route53.getZone({ name: "dev.mark8ly.com" })`).

- [ ] **Step 1:** Add `resource "aws_route53_zone" "development_dns"` with `provider = aws.development`, `name = "dev.mark8ly.com"`, `lifecycle { prevent_destroy = true }`, and `output "development_dns_name_servers"`.
- [ ] **Step 2:** `terraform plan` in `accounts/` (creds: `eval "$(aws configure export-credentials --profile tesserix-mgmt --format env)"`). Expected: exactly 1 to add, 0 to change, 0 to destroy. Show the owner; apply only after approval.
- [ ] **Step 3:** Give the owner the four NS values to add in Cloudflare (`mark8ly.com` zone, type NS, name `dev`, DNS only).
- [ ] **Step 4:** Verify: `dig +short NS dev.mark8ly.com @1.1.1.1` returns the four `awsdns` names.

---

### Task 2: Treat `dev.mark8ly.com` as its own base domain

Today each file takes the last two labels as the "TLD". Replace that with a longest-suffix match
against an ordered list of bases so `dev.mark8ly.com` wins over `mark8ly.com`.

**Files:**
- Modify: `apps/storefront/lib/host-policy.ts` (`MARK8LY_TLDS`, `classifyStorefrontHost`), `apps/storefront/lib/slug.ts`
- Modify: `apps/admin/lib/auth/host-policy.ts`, `apps/admin/middleware.ts:545-560` (`deriveCanonicalLoginOrigin`), `apps/admin/lib/auth/cross-domain-handoff.ts:174`
- Modify: `services/auth-bff/internal/adminhandoff/handler.go:175`, `services/marketplace-api/internal/domainvalidate/validate.go:81`
- Test: `apps/storefront/lib/host-policy.test.ts`, `apps/admin/lib/auth/host-policy.test.ts`, `services/marketplace-api/internal/domainvalidate/validate_test.go`

**Interfaces:**
- Produces (each TS app keeps its own copy, as today): `MARK8LY_BASES = ["dev.mark8ly.com", "mark8ly.com", "mark8ly.dev", "lvh.me"]` (longest first) and `splitMark8lyHost(host: string): { base: string; labels: string[] } | null` — `labels` are the labels left of the base, `[]` for the apex. Existing call sites use `base` where they used `tld` and `labels[0]` where they used `parts[0]`; a host with more than one label left of the base is `unknown`.

- [ ] **Step 1: Failing tests** (storefront `host-policy.test.ts`):
  - `dev.mark8ly.com` → `{ kind: "marketing", redirectTo: null }`
  - `www.dev.mark8ly.com` → `{ kind: "marketing", redirectTo: "dev.mark8ly.com" }`
  - `sugarcoat.dev.mark8ly.com` → `{ kind: "slug", slug: "sugarcoat" }`
  - `sugarcoat-admin.dev.mark8ly.com` → `{ kind: "unknown" }`
  - `a.b.dev.mark8ly.com` → `{ kind: "unknown" }`
  - all existing `mark8ly.com` cases still pass unchanged.
  Admin `host-policy.test.ts`: `admin.dev.mark8ly.com` → canonical; `sugarcoat-admin.dev.mark8ly.com` → slug `sugarcoat`; and `deriveCanonicalLoginOrigin` for `sugarcoat-admin.dev.mark8ly.com` → `https://admin.dev.mark8ly.com` (export it for the test if it is not exported).
  Go `validate_test.go`: a merchant claiming `shop.dev.mark8ly.com` is rejected as reserved.
- [ ] **Step 2:** Run `npm test -w @mark8ly/storefront -- host-policy`, `npm test -w @mark8ly/admin -- host-policy`, `go test ./internal/domainvalidate/` — expect the new cases to FAIL.
- [ ] **Step 3:** Implement `splitMark8lyHost` and switch the call sites. Go: add `"dev.mark8ly.com"` to `reservedZones`; in `adminhandoff` the existing `.mark8ly.com` suffix check already covers it (leave, add a comment-free test only if a test file exists there).
- [ ] **Step 4:** Re-run the three test commands — PASS. Also `npm run lint -w @mark8ly/storefront`.
- [ ] **Step 5:** Commit `feat(hosts): treat dev.mark8ly.com as its own base domain`.

---

### Task 3: CloudFront country header fallback

**Files:**
- Modify: `apps/onboarding/app/api/geo-currency/route.ts:27`, `apps/admin/lib/geo/geoMiddleware.ts:30`, and any other `CF-IPCountry` reader (`grep -rn CF-IPCountry apps`)

- [ ] **Step 1:** Wherever `CF-IPCountry` is read, read `cf-ipcountry ?? cloudfront-viewer-country`. If a test covers the reader, add a case: only `cloudfront-viewer-country: IN` set → country `IN`.
- [ ] **Step 2:** Run the app's tests; commit `feat(geo): accept CloudFront-Viewer-Country`.

---

### Task 4: `@repo/aws-runtime` package (SSM env + signed fetch)

**Files:**
- Create: `packages/aws-runtime/package.json` (`"name": "@repo/aws-runtime"`, `"type": "module"`, dependency `aws4fetch`, devDependency `vitest`, script `"test": "vitest run"`), `packages/aws-runtime/src/index.ts`, `src/ssm-env.ts`, `src/signed-fetch.ts`
- Test: `packages/aws-runtime/src/ssm-env.test.ts`, `src/signed-fetch.test.ts`

**Interfaces:**
- Produces:
  - `loadSsmEnv(spec?: string, fetchImpl?: typeof fetch): Promise<void>` — `spec` defaults to `process.env.SSM_ENV`; format `NAME=/param/path,NAME2=/path2` (identical to Go `pkg/config/ssmenv.go`); for each entry not already set, GET `http://localhost:2773/systemsmanager/parameters/get?withDecryption=true&name=<urlencoded path>` with header `X-Aws-Parameters-Secrets-Token: $AWS_SESSION_TOKEN`, set `process.env[NAME] = body.Parameter.Value`. Throws `Error("ssm-env: <path>: <status>")` on non-200; throws on a malformed entry. Never logs values. Empty/undefined spec → no-op.
  - `installSignedFetch(hosts?: string): void` — `hosts` defaults to `process.env.API_SIGV4_HOSTS` (comma-separated hostnames). Replaces `globalThis.fetch` once (idempotent) with a wrapper that, for requests whose URL hostname is in the set, signs with `aws4fetch` `AwsClient({ accessKeyId, secretAccessKey, sessionToken, service: "lambda", region: process.env.AWS_REGION })` and sends; all other requests go to the original fetch untouched. Empty hosts → no-op.
  - `ensureAwsRuntime(): Promise<void>` — memoised: `await loadSsmEnv(); installSignedFetch();`.

- [ ] **Step 1: Failing tests**
  - `ssm-env.test.ts`: sets two vars from a fake fetch; skips a var already set (fake fetch not called for it); URL-encodes the path (`/mark8ly/development/a b` → `name=%2Fmark8ly%2Fdevelopment%2Fa%20b`); sends the token header; `missing parameter throws` (fake returns 400 → rejects with message containing the path, not the value); malformed entry `FOO` → rejects.
  - `signed-fetch.test.ts` (inject a fake original fetch by assigning `globalThis.fetch` before install, restore after): `signs matching host` (request to `https://abc.lambda-url.ap-south-1.on.aws/x` arrives with `authorization` starting `AWS4-HMAC-SHA256` and `x-amz-security-token`); `signs POST bodies` (POST with JSON body arrives with `x-amz-content-sha256` equal to the SHA-256 hex of the body); `keeps caller headers` (`X-Internal-Auth` still present); `leaves other hosts alone` (`https://api.stripe.com/v1` arrives with no `authorization`); `idempotent` (installing twice signs once).
- [ ] **Step 2:** `npm install` at repo root, then `npm test -w @repo/aws-runtime` — FAIL.
- [ ] **Step 3:** Implement the three functions.
- [ ] **Step 4:** `npm test -w @repo/aws-runtime` — PASS.
- [ ] **Step 5:** Commit `feat(aws-runtime): SSM env loader and SigV4 fetch for Lambda`.

---

### Task 5: Wire the runtime into storefront and onboarding

**Files:**
- Create: `apps/storefront/instrumentation.ts`, `apps/onboarding/instrumentation.ts`
- Modify: `apps/storefront/next.config.ts`, `apps/onboarding/next.config.ts` (add `"@repo/aws-runtime"` to `transpilePackages`), both `package.json` (dependency `"@repo/aws-runtime": "*"`)
- Modify: `apps/storefront/middleware.ts`, `apps/onboarding/middleware.ts`

**Interfaces:**
- Consumes: `ensureAwsRuntime()` from Task 4.

- [ ] **Step 1:** `instrumentation.ts` in each app: `export async function register() { if (process.env.SSM_ENV || process.env.API_SIGV4_HOSTS) { const { ensureAwsRuntime } = await import("@repo/aws-runtime"); await ensureAwsRuntime(); } }`.
- [ ] **Step 2:** In each `middleware()` body, first line: the same guarded `await ensureAwsRuntime()` (middleware may be bundled separately from the server). Move any module-top-level `process.env` reads in `apps/storefront/middleware.ts` that the middleware depends on (API URL, internal secret, storefront key) inside the function so they are read after loading.
- [ ] **Step 3:** Verify GKE behaviour is unchanged: with neither env var set, `npm test -w @mark8ly/storefront`, `npm test -w @mark8ly/onboarding`, and `npm run build -w @mark8ly/storefront` / `-w @mark8ly/onboarding` all pass.
- [ ] **Step 4:** Commit `feat(storefront,onboarding): load SSM secrets and sign API calls on AWS`.

---

### Task 6: S3 media store in marketplace-api

**Files:**
- Create: `services/marketplace-api/internal/media/s3.go`, `internal/media/s3_test.go`
- Modify: `services/marketplace-api/pkg/config/config.go` (+ `config_test.go` `clearAll`), `cmd/marketplace-api/main.go` (the two uploader construction sites, ~:395-415 and ~:845-870), `go.mod`

**Interfaces:**
- Produces:
  - `type S3API interface { HeadObject; CopyObject; DeleteObject }` and `type S3Presigner interface { PresignPutObject; PresignGetObject }`, each method with the exact `*s3.Client` / `*s3.PresignClient` signature, so tests fake them.
  - `func NewS3Uploader(client S3API, presign S3Presigner, bucket string) *S3Uploader` implementing every interface `*GCSUploader` implements: `Verify`, `SignedUploadURL`, `SignedReadURL`, `SetCacheControl`, `Delete`, `BucketName`.
  - Config: `MediaStore string envconfig:"MARKETPLACE_MEDIA_STORE" default:"gcs"` (`gcs` | `s3`), `S3Bucket string envconfig:"MARKETPLACE_S3_BUCKET"`, `PrivateS3Bucket string envconfig:"MARKETPLACE_PRIVATE_S3_BUCKET"`. When `MediaStore == "s3"`, main.go builds S3 uploaders for both buckets instead of GCS (same variables, same fake fallback when the bucket is empty); `MARKETPLACE_MEDIA_PUBLIC_BASE_URL` is used unchanged.
- Behaviour pinned by the GCS implementation: `Verify` returns `ErrNotFound` for a missing key; `Delete` of a missing key returns nil and of `""` returns an error; `SetCacheControl` keeps the object's existing `ContentType` (S3: `CopyObject` onto itself with `MetadataDirective: REPLACE`, `ContentType` from `HeadObject`).

- [ ] **Step 1: Failing tests** `s3_test.go` with fakes: `TestS3VerifyMissingIsErrNotFound`, `TestS3VerifyReturnsSizeAndType`, `TestS3DeleteMissingIsNil`, `TestS3DeleteEmptyKeyErrors`, `TestS3SetCacheControlKeepsContentType`, `TestS3SignedUploadURLPassesContentTypeAndExpiry` (presigner receives `ContentType` and expiry 15m, returned `expiresAt` ≈ now+15m), `TestS3ImplementsMediaInterfaces` (compile-time `var _ Uploader = (*S3Uploader)(nil)` etc.). Config test: default `MediaStore` is `"gcs"`.
- [ ] **Step 2:** `go test ./internal/media/ ./pkg/config/` — FAIL.
- [ ] **Step 3:** `go get github.com/aws/aws-sdk-go-v2/service/s3 github.com/aws/aws-sdk-go-v2/config`; implement; wire main.go (`awsconfig.LoadDefaultConfig`, `s3.NewFromConfig`, `s3.NewPresignClient`).
- [ ] **Step 4:** `go vet ./... && go test ./...` in `services/marketplace-api` — PASS.
- [ ] **Step 5:** Commit `feat(media): S3 store selected by MARKETPLACE_MEDIA_STORE`.

---

### Task 7: SST — media buckets, CDN, frontends, DNS

**Files:**
- Modify: `infra/aws/sst.config.ts`, `infra/aws/README.md`

**Interfaces:**
- Consumes: zone from Task 1; `S3Uploader` config names from Task 6; `SSM_ENV` / `API_SIGV4_HOSTS` from Tasks 4–5.
- Produces: outputs `onboarding`, `storefront`, `cdn` URLs.

- [ ] **Step 1: Media.** Two `sst.aws.Bucket`s, `Media` and `MediaPrivate` (no public access; `MediaPrivate` gets CORS for browser PUT from `https://*.dev.mark8ly.com`, `Media` likewise for admin uploads later). `sst.aws.Router` or CloudFront distribution `Cdn` on `cdn.<base>` with `Media` as origin via OAC. Backend task and both API Lambdas get `MARKETPLACE_MEDIA_STORE=s3`, `MARKETPLACE_S3_BUCKET`, `MARKETPLACE_PRIVATE_S3_BUCKET`, `MARKETPLACE_MEDIA_PUBLIC_BASE_URL=https://cdn.<base>`, and `link: [media, mediaPrivate]` (SST grants object read/write/delete on just those buckets).
- [ ] **Step 2: Stage domain.** `const base = { development: "dev.mark8ly.com" }[$app.stage]` (production added at cutover); `dns: sst.aws.dns({ zone: <zone id from getZone> })`. Change the API Lambdas' and Backend's `ADMIN_BASE_URL_TEMPLATE`, `STOREFRONT_BASE_URL_TEMPLATE`, `ONBOARDING_BASE_URL`, `ADMIN_RESET_BASE_URL` to use `base`.
- [ ] **Step 3: Frontends.** `new sst.aws.Nextjs("Onboarding", { path: "../../apps/onboarding", openNextVersion: "3.10.4", domain: { name: base, aliases: ["www." + base], dns }, server: { architecture: "arm64" }, ... })` and `new sst.aws.Nextjs("Storefront", { path: "../../apps/storefront", domain: { name: "*." + base, dns }, ... })`. Each gets:
  - `environment`: every non-secret var the GKE chart sets for that app (`tesserix-k8s/charts/apps/mark8ly-{onboarding,storefront}/values.yaml` + `templates/deployment.yaml`), with URLs mapped: storefront `MARKETPLACE_API_URL` = storefront function URL (no trailing slash), `PLATFORM_API_URL` = storefront function URL + `/platform`; onboarding `MARKETPLACE_API_URL` = admin function URL, `PLATFORM_API_URL` = admin function URL + `/platform`; `API_SIGV4_HOSTS` = both function URL hostnames; storefront `STOREFRONT_BASE_DOMAIN=<base>`; onboarding `BASE_URL=https://<base>`, `NEXT_PUBLIC_ADMIN_URL_TEMPLATE=https://{slug}-admin.<base>`. Leave `AUTH_BFF_URL`, `OTTO_*`, `POSTHOG_*`, `OPENPANEL_*`, `NEXT_PUBLIC_GIP_*` unset.
  - `SSM_ENV` (storefront): `MARKETPLACE_STOREFRONT_KEY=storefront-key`, `MARKETPLACE_INTERNAL_AUTH_SECRET=internal-auth-secret`, `PLATFORM_INTERNAL_AUTH_SECRET=platform-internal-auth-secret`, `SESSION_ENCRYPT_KEY=marketplace-api/customer-session-secret`. Onboarding: whichever of those its chart sets. Reuse `asLambdaSsm` / `ssmRead`.
  - `permissions`: `ssmRead(...)` for its params, and `lambda:InvokeFunctionUrl` on the two API functions (condition `lambda:FunctionUrlAuthType = AWS_IAM`).
  - Server function layer: the Parameters and Secrets extension layer already used by `api()`.
  - The storefront's `sharp` must be the linux-arm64 build: if OpenNext doesn't include it, add `@img/sharp-linux-arm64` to the server bundle via `server.install: ["sharp"]` (OpenNext option).
- [ ] **Step 4:** `npx sst diff --stage development`; show the owner; deploy only on approval. Expected: new buckets, CDN, two Nextjs sites, certificates, DNS records; API Lambdas and Backend updated in place; no deletes of the database or existing parameters.
- [ ] **Step 5:** Verify: `curl -sI https://dev.mark8ly.com` → 200; `curl -sI https://sugarcoat.dev.mark8ly.com` → 200; server logs show no `ssm-env` error. Update README (pieces table, new outputs). Commit `feat(infra): onboarding, storefront and S3 media on AWS`.

---

### Task 8: Copy media, rewrite URLs, development safety

**Files:**
- Create: `infra/aws/scripts/copy-media.sh`, `infra/aws/scripts/rewrite-media-urls.sql`, `infra/aws/scripts/dev-safety.sql`

**Interfaces:**
- Consumes: bucket names (SST outputs), DB access via SSM port-forward (README "First bring-up").

Development currently references media as `https://cdn.mark8ly.com/...` (product_media.url 251, order_items.image_url 18, store_branding.seo_og_image_url 1) and `https://storage.googleapis.com/<public-bucket>/...` (store_branding logo/favicon/hero/homepage_content, user_profiles.avatar_url).

- [ ] **Step 1:** `copy-media.sh <stage>`: `gcloud storage cp -r gs://<public bucket>/* ` → temp dir → `aws s3 sync` to `Media`; same for the private bucket → `MediaPrivate`. Read-only on GCS (it is a prod read: show the owner the command and run only on approval). Print object counts on both sides; they must match.
- [ ] **Step 2:** `rewrite-media-urls.sql` with psql vars `:to` (`https://cdn.dev.mark8ly.com`): `replace(col, 'https://cdn.mark8ly.com', :'to')` and `replace(col, 'https://storage.googleapis.com/<public bucket>', :'to')` on exactly the columns listed above (`homepage_content` via `::text` replace cast back to jsonb), inside one transaction, printing per-column counts. Run twice: second run must report 0 changes.
- [ ] **Step 3:** `dev-safety.sql`, run after every data copy into development: `UPDATE payment_gateway_configs SET is_active = false WHERE mode = 'live'`; `UPDATE webhook_subscriptions SET <active flag> = false` (check column name); print counts. (Today: 0 live configs, 0 webhook subscriptions.) Add a line to README's prod-copy recipe.
- [ ] **Step 4:** Commit `feat(infra): media copy, URL rewrite and development safety scripts`.

---

### Task 9: End-to-end check (Phase 1 done)

- [ ] **Step 1:** In a browser: `https://sugarcoat.dev.mark8ly.com` shows Sugarcoat's home page with images loading from `cdn.dev.mark8ly.com` (check one image URL in DevTools).
- [ ] **Step 2:** A product page, add to cart, cart page, guest checkout up to the payment step render without error. Do not complete a payment.
- [ ] **Step 3:** `https://dev.mark8ly.com` renders the marketing and signup pages (finishing signup is Phase 2).
- [ ] **Step 4:** `https://sugarcoat-admin.dev.mark8ly.com` and `https://admin.dev.mark8ly.com` return the storefront's not-found page (admin arrives in Phase 2), not a 5xx.
- [ ] **Step 5:** CloudWatch: no 5xx and no `ssm-env` / signature errors in the two Next.js server functions or the API Lambdas during the above.
- [ ] **Step 6:** Update the memory note and README "Not here yet".
