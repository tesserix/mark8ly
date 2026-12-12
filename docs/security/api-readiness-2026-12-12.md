# API security and reliability review — 2026-12-12

## Scope and result

Baseline: `67dab35aa0ed088c80ee5a8d81ffe1ba2239ec4d` on `tesserix/mark8ly`.
The current release is a consolidated Go marketplace API with embedded platform routes,
Next.js BFFs, Lambda HTTP adapters, and Fargate background workers. The older separate
service layout in the original working directory is no longer the remote release layout.
All work was isolated from that directory's unrelated uncommitted changes.

The [route inventory](api-inventory.json) records 676 HTTP declarations: 536 Go route
registrations and 140 Next.js exports across 124 route files. It includes source locations,
Go registration functions, router receivers and explicitly declared handlers. It is a
static inventory: group prefixes, inherited middleware, dynamic registrations, server
actions, and effective object authorization require source and runtime review. It is
not an OpenAPI contract or proof that every authorization combination is safe.

This patch improves the reviewed disclosure, abuse and dependency-failure paths. It does
**not** establish complete production readiness. The shared WAF posture and distributed
quota gaps below remain open. No production personal data or live request logs were read
for this review, and test fixtures are synthetic.

## Threat boundaries

The protected assets are customer/staff contact details, addresses, verification codes,
credentials, sessions, payment-related data and rejected identity assertions. Relevant
actors include unauthenticated clients, authenticated principals of another tenant,
malicious integration inputs and readers of internal observability systems. A trusted
network or an internal log destination does not authorize disclosure. Verified identity,
resource scope and safe output remain independent controls.

## Changes

| Area | Previously | Result |
| --- | --- | --- |
| Application logging | Personal recipients, message fields and arbitrary errors/objects could be serialized. Workers and CLIs also constructed independent handlers. | Shared handlers redact sensitive keys and arbitrary objects, preserve safe error classes, and apply to API/platform/worker/maintenance loggers. Personal fields are removed from the reviewed call sites. Global `slog` uses the same policy. |
| HTTP diagnostics | Raw URL paths exposed path identifiers and link tokens. Default Gin panic recovery could dump request headers and panic details. Unknown methods could create arbitrary labels. | Logs use registered templates or `unmatched`, recovery emits a safe event, and unknown methods become `OTHER` in logs and Prometheus labels. Request routing is unchanged. |
| SQL logging | GORM's default logger could render SQL parameter values. | Query logging is disabled at the shared database constructor. Application errors retain safe classifications. |
| SAML | The dependency's default rejection hook logs the complete rejected XML assertion and private provider error. | The service provider installs a safe hook: error type and a generic 403, without the assertion or provider payload. |
| Traces | HTTP instrumentation could export full URLs, client details, status descriptions and exception text independently of logs. | Both OTLP exporters apply an operational attribute allowlist, route-based span names, stripped trace state, and payload-free events/links/status descriptions. Timing, span IDs, status and route remain available. |
| Rate-limit identity | The public IP limiter selected the first arbitrary `X-Forwarded-For` entry. | Gin's explicit proxy policy selects identity. Default trust is empty; Lambda trusts only its loopback Web Adapter peer. Tests cover spoofed chains and trusted/untrusted peers. |
| Limiter memory/lifecycle | Several token/sliding-window maps retained unbounded identities. Cleanup ran forever for some closures; promo entries could expire before a daily burst refilled. API key changes did not update cached limits. | Identity maps are capped at 10,000 and shed new identities when full. Idle cleanup respects refill windows. Sliding windows share a bounded implementation. API key limit reductions apply immediately; stop is concurrency-safe. Break-glass degraded counters saturate at the lockout threshold and release expired capacity. |
| Retry guidance | Some throttled responses omitted retry information. | IP/user/promo middleware and API-key middleware include `Retry-After`. |
| Input budget | Most handlers had no application-wide request-read cap. | Every Gin engine wraps request bodies with a 32 MiB read limit. Oversized declared lengths return 413; chunked excess reaches the handler's input-error mapper. This also bounds multipart parsing, rather than relying solely on its memory/spill threshold. |
| Notification failure | A 30-nanosecond context was created and ignored. Provider/render errors were returned verbatim. Log-only senders recorded message bodies and codes. | Render/send share a real 30-second deadline, failures return stable safe messages, and log-only delivery records only sizes. |
| Tax registries | Default or injected clients could wait without a deadline. | Registry clients are copied and capped at ten seconds, preserving shorter deadlines without mutating a shared client. |
| Next.js API logs | Notification, journal and audit-list failure logs included raw upstream exceptions or response messages. | Those failure logs keep static event text and safe status codes. |
| CI | The old added-line grep could miss multiline fields and allowed a label-based bypass. | AST inspection checks complete Go logging calls, including nested groups and context methods, with regression fixtures. It runs in the primary policy checks and the dedicated privacy workflow without that bypass. |

Existing authorization, tenancy, identity, payment and asynchronous worker behavior was
checked through the repository suites. Existing webhook delivery already uses signed
requests, bounded attempts, leased claims and dead-letter state; the platform outbox uses
leased database claims. Those mechanisms were retained. This patch does not claim new
exactly-once delivery or turn synchronous request/response APIs into background jobs.

## Open production blockers and limits

The [enforcement follow-up](api-enforcement-2026-12-13.md) records the subsequent
implementation and separate live/deletion acceptance for items 1, 2 and 4 below.
The following list describes the initial release baseline.

1. **Shared production WAF rules are observational.** Read-only AWS discovery in
   production account `838547582458` found `prod-cloudfront`: the rate-based rule uses
   `Count` (2,000 requests per five minutes), and the AWS managed rule groups use
   `OverrideAction: Count`. Default action is `Allow`. These rules do not block abuse.
   The shared ACL is owned by the foundation stack, not this application. A reviewed,
   application-scoped enforcement rollout is needed; silently changing shared rules
   would affect other products.
2. **Application quotas remain process-local.** Bounded memory and correct proxy trust
   do not make IP, user, promo or API-key allowances global across Lambda instances or
   Fargate tasks. Exact global quotas need a shared atomic counter/store or appropriate
   enforcing edge rules. The durable break-glass login window remains database-backed;
   its bounded local fallback is still only degraded protection.
3. **Proxy provenance needs deployed acceptance.** Loopback is trusted only for the
   in-process adapter. Verify real CloudFront → BFF → IAM function requests preserve a
   non-spoofable rightmost visitor identity, and test mobile/direct callers separately.
   Do not expand proxy CIDRs to all addresses to make an IP test pass.
4. **Historical observability is unchanged.** New filtering does not erase existing
   CloudWatch/trace records. Production Lambda groups inspected have 30-day retention.
   Historical access, retention and any necessary incident response need their owners;
   no logs were deleted and no credentials were rotated by this change.
5. **This is not a complete assurance exercise.** Per-object authorization acceptance,
   end-to-end signed-out/tenant-switch/payment flows, load/capacity/SLO testing, restore
   drills, external provider live acceptance, and privacy lifecycle obligations have not
   all been demonstrated for this exact deployment. Local request/adapter tests and the
   route inventory are not substitutes.
6. **Workspace dependency findings remain.** `npm audit --omit=dev --audit-level=high`
   reported zero high/critical findings and 45 moderate findings, including mobile
   PostHog/CSS selector and glob/Jest dependency chains. Suggested fixes include major
   changes; no unrelated mobile/toolchain upgrades were folded into this patch.

## Verification

Executed locally:

- `go vet ./...`, `go build ./...`, and `go test -race ./...` in `services/marketplace-api`.
- Targeted regression tests first failed for the original disclosure, forwarding,
  deadline and limit-update behavior, then passed after the fixes.
- A disposable loopback PostgreSQL cluster was initialized with trust authentication,
  marketplace/platform migrations, and reference seeds. No live datastore was changed.
- Equivalent CI integration stages: `go test -tags=integration -p 1 -count=1` for the
  marketplace package set and then `./internal/platform/...` with the platform search
  path. The complete run produced 192 passing package results.
- `go test ./...` in `packages/platformauth`.
- `govulncheck ./...`: no reachable vulnerabilities; five imported-package findings
  were reported as not called by this code.
- Admin and onboarding `check-types`, `lint` and production builds; admin unit suite: 483 passing tests.
- `npm ci --ignore-scripts --no-audit --no-fund` produced an isolated install from the
  unchanged lockfile after stale cache resolution failures. Both production builds then passed.
- `python3 scripts/security/test_log_guard.py`: four regression cases; AST scan of
  all first-party service logging; `python3 .github/scripts/test-ci-contract.py`.
- `node --test infra/aws/scripts/*.test.mjs`: 175 passing deployment-guard tests.
- `npm run format:check` and `git diff --check`.

Exact-commit CI, dev runtime acceptance and production promotion are tracked by the
release outcome; do not infer them from local results. Production's GitHub environment
has a required-reviewer gate.

Regenerate the static inventory from the repository root:

```sh
go run scripts/security/api-inventory/main.go > docs/security/api-inventory.json
```

## Compatibility and rollout

No new migration, data deletion, credential rotation or dependency update is included.
Logging becomes intentionally less verbose: use route/status, correlation identifiers,
error classes and source locations rather than provider text. Trace names for non-HTTP
operations become `operation` and arbitrary trace attributes are not exported.
Uploads over 32 MiB are now rejected, including on direct ECS ingress; clients should
use bounded batches or the existing object-upload flow. Lambda payload limits may be
lower. Operators relying on forwarded IPs must configure verified proxy peers explicitly.

Development target: AWS account `737498657979`, `ap-south-1`, `mark8ly` SST stage
`development`; consolidated marketplace Lambda functions and backend Fargate service.
Changes must ship through the owning repository's development workflow. Production is
account `838547582458`, same region, stage `production`, using the existing promotion
workflow and required reviewer. Do not represent this patch as blanket production
security sign-off while the open blockers remain.
