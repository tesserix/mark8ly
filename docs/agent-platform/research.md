# Mark8ly Agent Platform: Research and Design

Status: research draft for review. Nothing here is built. Date: 2026-12-13.

Companion file: [`architecture.html`](./architecture.html) (interactive architecture, order journey, scenario catalog, admin UX journeys).

Legend used throughout: **[V]** verified in code or docs I read, **[P]** proposal, **[N]** from earlier project notes, not re-verified today.

---

## 1. Summary

Merchants on Mark8ly spend their day doing the same reactive work: confirm orders, buy shipping labels, chase failed deliveries, approve returns, answer tickets, watch stock, send campaigns. Almost all of it is already an authenticated admin API call [V]. That makes an agent platform feasible without new business logic: an agent is a **delegated, scoped, audited admin user** that reacts to events, reasons over store data, and calls the same endpoints a human would.

Recommendation [P]:

1. Build a new **agent-runtime service** (Python on the ADK base image, per workspace rule 6) that never touches the database directly. It acts only through a **tool gateway** that wraps marketplace-api admin routes.
2. Give every agent **four autonomy tiers** (observe, draft, act with approval, act automatically) and make money movement, customer messaging, and identity/billing changes **approval-required by default**.
3. Start with one wedge: **order-to-delivery autopilot + daily digest + low-stock watcher**. These have the clearest triggers, the safest actions, and the most visible time savings.
4. Use deterministic rules for simple triggers and call the LLM only where language or judgment is needed. This controls cost and makes behaviour predictable.

---

## 2. What the codebase already gives us

### 2.1 Events an agent can listen to

| Source | What it carries | Evidence |
|---|---|---|
| Outbox events | `product.*`, `category.*`, `order.placed/confirmed/fulfilled/cancelled/refunded`, `return.requested/approved/received/refunded/rejected`, `abandoned_cart.recovery_email` | `internal/outbox/models.go` [V] |
| Order timeline | `created`, `status_changed`, `payment_recorded`, `fulfilled`, `cancelled`, `refunded`, `return_*`, `shipment_created/in_transit/out_for_delivery/delivered/exception`, `pickup_scheduled` | `internal/order/events.go` [V] |
| Merchant notifications | `new_order`, `low_stock`, `return_requested`, `payment_received`, `review_submitted`, `order_cancelled`, `order_fulfilled`, `system_alert`, `order_shipped`, `order_delivered`, `refund_processed` | `internal/notification/models.go` [V] |
| Live channels | admin `GET /stream` (SSE) and `GET /ws` (WebSocket) | `handlers/admin/routes.go` [V] |
| Carrier webhooks | Delhivery webhook handler | `handlers/webhooks/delhivery_webhook.go` [V] |
| Payment webhooks | Stripe, Razorpay, Cashfree, PayPal gateways | `internal/payment/*` [V] |
| Schedules | existing cron binaries: `reconciliation-cron`, `refund-sweep-cron`, `fx-rate-refresh`, `arbitrage-rotator` | `cmd/*` [V] |

The outbox publisher polls every 2s in batches of 100 and every row carries a top-level `store_id` [V]. That is a clean, tenant-tagged trigger feed. It is also a *watermark* feed today, not a subscriber API, so the agent runtime needs either a new consumer on the same table or a fan-out topic [P].

### 2.2 Actions an agent can take (existing admin API)

All under `/api/v1/admin/stores/:storeId/...` [V from `handlers/admin/routes.go`]:

- **Orders:** confirm, fulfill, cancel, refund, email invoice, email receipt.
- **Shipments:** create, list, update status, get label, email label, refresh tracking, schedule pickup, cancel.
- **Returns:** create for an order, approve, reject, set pickup, mark received, mark refunded.
- **Catalog:** products CRUD, copy, bulk, CSV export, variants, media upload and recrop, categories, CSV import jobs with error reports.
- **Customers:** tags, notes, block, unblock, recovery email, segments, loyalty program and balance adjust, referrals.
- **Marketing:** campaigns (create, send, schedule, pause, resume), coupons (enable, disable), gift cards, abandoned carts list.
- **Reviews and support:** approve, reject, feature, reply; tickets reply and status.
- **Insights:** dashboard, sales, orders, customers, reviews reports.
- **Settings:** payment provider keys and test, tax, shipping, domains verify and status refresh, notification preferences, pages, themes, team, SSO.
- **Billing:** subscription, change plan with preflight, invoices.

### 2.3 Guardrails we can reuse

| Mechanism | How it helps | Evidence |
|---|---|---|
| Order and payment state machines | Illegal transitions are rejected server-side. Order: pending to confirmed or cancelled, confirmed to fulfilled or cancelled, fulfilled and cancelled terminal. Payment is a separate axis and carries refunds. | `internal/order/status.go` [V] |
| FGA roles | owner, admin, manager, staff, viewer, with per-domain role files (orders, settings, campaigns, customers, reviews, tickets, CSV, loyalty, branding, pages) | `internal/authz/*` [V] |
| Plan gates | feature matrix per plan: `read_api`, `full_read_write_api`, `shipping_labels`, `returns`, `reviews`, `tickets`, `gift_cards`, `csv_import_export`, campaign email quota, transactional emails | `internal/plangate/matrix.go` [V] |
| Audit | actor types `user`, `system`, `api`; status success or failure; severity info, warning, critical | `internal/audit/models.go` [V] |
| API keys | hashed keys with scopes, rate limit and last-used tracking. Scopes today: products, orders, customers, categories, coupons (read and write). | `internal/apikeys/*` [V] |
| Idempotency table | `Idempotency-Key` rows with stored response and expiry | `internal/idempotency/models.go` [V] |
| Refund saga | coordinator, resolver, sweeper, gift-card split, shipment-cancel step | `internal/orderrefund/*`, `shipmentcancel/*` [V] |
| CLI authorization model | effective permission is the intersection of approved grant operations, current FGA permission, tenant and store ownership, plan capability, authentication assurance, and legal state transition | `docs/cli/design.md` [V] |

The CLI design already argues the principle an agent needs: *login is not blanket authority*; read and draft are separated from publishing, customer messaging, refunds, domain deletion, identity changes [V]. The agent platform should reuse that model rather than invent a second one.

### 2.4 Gaps that matter

1. **No agent identity.** Audit has `user`, `system`, `api`. Add `agent` so every automated action is attributable and filterable [P].
2. **API key scopes are too coarse and too narrow.** No scopes for shipments, returns, refunds, campaigns, reviews, tickets, settings [V]. An agent needs a separate grant model, not these keys [P].
3. **Idempotency is not universal.** The CLI design explicitly warns not to assume `Idempotency-Key` on handlers that do not support it [V]. The tool gateway must carry its own operation identity and reconcile on timeout instead of retrying blindly [P].
4. **Outbox is not a subscriber API** (see 2.1) [V].
5. **No LLM integration found** in the code I read [V]. Otto is a support chat service with a bridge (`internal/ottobridge`) and is currently hidden in the admin UI (`docs/otto-disabled.md`) [V].
6. **Prior notes mention an SLM stack** (slm-router, mcp-gateway, slm-inference, a `mark8ly-mcp` tenant) [N]. Verify before deciding build vs reuse (open question Q3).

---

## 3. Approaches considered

| | A. Embed in marketplace-api (Go) | B. Separate agent-runtime + tool gateway (recommended) | C. Rules/workflow engine only, no LLM |
|---|---|---|---|
| Idea | Add LLM calls and a scheduler inside the existing API process | New service; acts only through the admin API as a delegated principal | If-this-then-that automations the merchant configures |
| Pros | Fastest to a demo, direct data access | Blast radius isolated, scales and fails independently, LLM keys never near the core API, reuses authz and audit, matches ADK rule | Cheap, predictable, easy to explain |
| Cons | LLM latency and cost leak into the core API, a prompt bug can touch any table, hard to bound failures | New service to run, needs a trigger feed and grant model | Cannot read a customer email, judge a return, or write a product description; merchants outgrow it quickly |
| Fit | Poor: violates "one authoritative writer", couples failure domains | Good | Good as the **fast path inside B** |

Pick **B**, with C's deterministic rules as the first stage of every trigger. Example: "low stock under 5" is a rule; "draft a supplier reorder email" is an LLM step. This is the cheapest design that still delivers judgment where it matters.

---

## 4. Target architecture [P]

```
Surfaces         Admin web | Mobile admin | CLI | Email/push/WhatsApp digests
                     |
Agent Studio API  create/edit agents, grants, approvals inbox, run history
                     |
Agent Runtime (new, Python ADK)
   Trigger Router -> Run Orchestrator -> Planner (LLM) -> Policy Engine
                                              |                |
                                        Memory/Knowledge   Approval Queue
                                              |
                                        Tool Gateway (typed tools, per-run scoped token)
                     |
marketplace-api admin routes (existing)  -> authz/FGA, plangate, audit, outbox
                     |
Postgres | Pub/Sub or outbox consumer | SendGrid | carriers | payment gateways
```

Components:

- **Trigger Router.** Normalises events (outbox, order timeline, webhooks, cron, merchant chat, CLI) into `AgentEvent {tenant_id, store_id, kind, ref, occurred_at, dedupe_key}`. Dedupe key prevents double runs on at-least-once delivery.
- **Run Orchestrator.** Starts a run per matching agent, enforces per-tenant concurrency, token budget, and wall-clock deadline. Persists every step so runs can resume or be audited.
- **Planner.** LLM reasoning over a bounded context pack: the event, the entity, store policy (return window, shipping rules), and the agent's instructions. Output is a list of proposed **tool calls**, never free-form side effects.
- **Policy Engine.** Deterministic, no LLM. For each proposed call evaluates: agent grant, autonomy tier for that action class, FGA permission of the owning user, plan gate, legal state transition, spend and volume limits, quiet hours. Result: `allow`, `needs_approval`, `deny` with a reason code.
- **Tool Gateway.** One typed tool per admin action, with input schema, risk class, and idempotent operation identity. Mints a short-lived, store-bound token per run. The LLM never sees credentials. Candidate implementation: MCP over the existing gateway [N].
- **Approval Queue.** Pending proposals with a human-readable diff ("Refund INR 1,299 to order #1042, reason: item damaged, evidence: 2 photos"). Approve, edit, reject. Expiry and escalation.
- **Memory/Knowledge.** Per-store: policies, tone of voice, FAQ, product facts, past decisions and merchant corrections. Tenant-partitioned, deletable, never shared across tenants.
- **LLM Router.** Model selection per step (small model for classification, larger for drafting), caching, cost accounting per tenant.

Data ownership: agent definitions, grants, runs, steps, approvals, memories are owned by the agent platform. Business entities remain owned by marketplace-api; the agent mutates them only through its API [P]. Per workspace rule 4, any SQL schema for these tables lives in `tesserix-k8s/charts/apps/db-schema-bootstrap/schemas/...`, and the app repo holds ORM models only. LLM provider keys belong in OpenBao.

### 4.1 Authorization model [P]

```
effective permission =
    agent grant (what the merchant enabled)
  ∩ granting user's current FGA role
  ∩ tenant and store ownership
  ∩ plan capability (plangate)
  ∩ autonomy tier for the action class
  ∩ legal state transition (order/payment machines)
  ∩ run limits (amount, count, quiet hours)
```

Revoking the granting user, downgrading the plan, or removing a grant immediately narrows the agent. The agent never holds more than its owner.

### 4.2 Autonomy tiers [P]

| Tier | Meaning | Default for |
|---|---|---|
| T0 Observe | Reads, summarises, alerts. No writes. | New agents, all read domains |
| T1 Draft | Prepares changes (reply, campaign, product copy) that a human publishes | Customer-facing text, catalog edits |
| T2 Approve | Proposes an exact action, human taps approve | Refunds, cancellations, label purchase, returns decisions, campaign send, price changes |
| T3 Auto | Executes within limits and logs | Confirm low-risk paid orders, tracking sync, tag customers, low-stock alerts, internal notes |

Never T3 without an explicit, separate opt-in and hard limits: refunds, payment provider keys, domain changes, team and role changes, billing, deleting anything, bulk messaging.

---

## 4A. Full platform architecture [P]

Section 4 showed the runtime. This section adds the planes around it. Everything in 4A is a proposal; Bedrock, Vertex, MCP gateway, RAG, sandbox and human-in-the-loop are your requirements, the specific mechanisms are my recommendations.

### 4A.1 Five planes

| Plane | Purpose | Components |
|---|---|---|
| Experience | Where merchants and staff interact | Admin web, mobile admin, CLI, email/push/WhatsApp, approval inbox |
| Control | Define, govern and release agents | Agent Studio API, Spec Registry, Skills Registry, Release Manager, Governance console |
| Runtime | Execute runs | Trigger Router, Orchestrator, Planner, Policy Engine, Approval Queue |
| Model and tool | Reach models and the business | **LLM Gateway** (Bedrock + Vertex), **MCP Gateway**, tool adapters to marketplace-api |
| Knowledge | Ground the agent in tenant facts | Ingestion, tenant-partitioned index, retrieval service, policy store, memory |

A sixth, orthogonal layer is **Safety**: input/output guardrails, PII redaction, injection defence, audit, kill switch. It wraps the model plane and the tool plane rather than sitting in one place.

### 4A.2 Request path (one run, end to end)

1. **Trigger.** Event arrives (outbox, webhook, cron, merchant chat). Router dedupes and creates a run bound to `{tenant, store, agent, spec_version}`.
2. **Context build.** Orchestrator asks the Retrieval Service for tenant policy and facts (4A.4) and the MCP Gateway for read-only live data (order, customer, inventory).
3. **Model call.** Planner sends a prompt to the **LLM Gateway**, never to a provider directly.
4. **LLM Gateway** applies, in order: tenant and run identity check, budget and rate limit, input guardrails (injection screen, PII redaction), prompt-cache lookup, model routing, provider call with failover, output guardrails, cost metering, trace.
5. **Plan.** Model returns structured tool proposals plus a rationale and policy citations.
6. **Policy Engine** decides allow, needs_approval or deny (4.1 formula, plus citation check from 4A.4).
7. **Act.** Allowed calls go through the **MCP Gateway**, which re-checks identity, tool allowlist and schema, rate-limits, then calls the marketplace-api admin route with a run-scoped token. Calls needing approval go to the Approval Queue first.
8. **Record.** Audit row (actor `agent`), run trace, notification to the merchant.

### 4A.3 LLM Gateway (Bedrock and Vertex)

One internal API in front of both clouds. Agents and skills reference a **logical model alias** (`fast-classify`, `draft-quality`, `reason-deep`, `embed-default`), never a provider model ID. The gateway maps alias to provider and model per environment.

| Concern | Design |
|---|---|
| Providers | Amazon Bedrock and Google Vertex AI behind one adapter interface. Candidate model families are chosen at implementation time from what each provider offers then (my knowledge of model catalogues may be out of date) |
| Routing | Alias to primary and fallback. Rules by task class, latency target, cost tier, tenant region, data-residency flag |
| Failover | Health-checked circuit breaker per provider and model. On timeout, 5xx, or throttling, retry on the fallback with the same prompt. Only for idempotent model calls, never for tool calls |
| Equivalence | Failover changes the model, so outputs differ. Gate by eval: an alias can only map to a model that passed that agent's eval suite (4A.7) |
| Auth | Workload identity, no long-lived keys in the runtime. Provider credentials in OpenBao, per workspace rule |
| Cost | Per-tenant, per-agent, per-run token and spend metering. Hard daily cap. Budget exhausted returns a typed error, the run degrades to T0 notify |
| Caching | Prompt prefix caching where the provider supports it. Exact-match response cache only for deterministic classification |
| Guardrails | Provider-native guardrails (Bedrock Guardrails, Vertex safety settings) **plus** our own filters. Do not rely on one vendor's filter as the only control |
| Observability | One trace per run: gateway span, provider span, retrieval span, tool spans. Metrics: latency, error, fallback rate, tokens, cost, guardrail blocks |
| Data handling | Region pinning per tenant. Provider-side retention and training opt-out confirmed in contract before launch (open Q2) |

**Cloud.** Production is AWS ap-south-1 with Cognito per `docs/cli/aws-release.md` [V], so Bedrock is primary and Vertex is the fallback, reached through federated identity and an egress allowlist. Older GKE notes in the workspace rules look stale for Mark8ly; confirm (Q8).

Open build-versus-buy: an existing proxy (for example LiteLLM-style) saves time but adds a dependency on a critical path. Notes mention an `slm-router` [N]; check whether it can be the gateway (Q3).

### 4A.4 Knowledge and RAG (tenant policies and governance)

**Principle.** Numbers and rules are enforced by code; prose is explained by retrieval.

| Kind | Example | Where it lives | Who enforces |
|---|---|---|---|
| Hard rule (structured) | return window in days, max auto-refund, quiet hours, allowed carriers | Typed tenant policy settings (versioned) | **Policy Engine** reads the structured value. The model is told the value but cannot override it |
| Soft policy (prose) | returns policy page, shipping policy, tone of voice, FAQ, brand guidelines | Store pages and uploaded documents | Retrieval grounds the model; output must cite chunks |
| Platform policy | legal minimums, prohibited actions, refund rules by region | Platform-owned, read-only to tenants | Highest precedence |
| Memory | merchant corrections, past decisions | Per-tenant memory store | Advisory only |

Store pages already exist as an admin domain (`settings/pages`, pages routes) [V]; policy prose can be ingested from there instead of asking merchants to re-enter it [P].

**Precedence (highest wins):** platform and legal policy, then tenant structured policy, then tenant prose policy, then agent instructions, then run context, then memory. A lower layer can never loosen a higher one.

**Pipeline:**
- *Ingest:* on page publish or document upload, chunk by section, attach metadata `{tenant_id, store_id, doc_id, version, effective_from, kind, locale}`, embed through the gateway's embedding alias, write to the index. Old versions kept for audit; retrieval returns only the effective version at decision time.
- *Index:* one logical index, **tenant filter enforced in the retrieval service from the run identity, never from the prompt**. Candidate stores: Postgres with pgvector and row-level security (fits the stack and tenant model), or managed Bedrock Knowledge Bases or Vertex Vector Search. Recommendation: start with Postgres + pgvector for tenant isolation and one fewer vendor; revisit at scale (Q7).
- *Retrieve:* hybrid (keyword + vector), metadata filter, rerank, top-k small. Always include the structured policy values.
- *Answer contract:* every proposal that depends on policy must carry citations `{doc_id, version, chunk_id}`. The Policy Engine rejects a policy-dependent proposal with no citation, and the Approval card shows the quoted text.
- *No policy found:* the agent does not guess. It escalates to the merchant ("no returns policy found for gift items") and offers to draft one. This is a first-class outcome.
- *Conflicts:* if retrieved prose contradicts the structured value, the structured value wins and the conflict is flagged to the merchant.
- *Freshness:* policy changes trigger re-index; a run pins the policy version it used, stored in the run record for audit.

**Governance** (what "adhere to it" means in practice): policy versions are immutable and dated; every decision stores the policy version and citations; a "policy conformance" eval checks that agent outputs match policy on a fixed set of cases; merchants get a **Policy health** view (missing policies, contradictions, stale documents).

### 4A.5 MCP Gateway

All tool access goes through one MCP gateway; the model and runtime never call marketplace-api directly.

| Function | Detail |
|---|---|
| Tool catalogue | One MCP tool per admin action, generated from the operation registry that the CLI design already calls for [V], so web, mobile, CLI and agents share one policy source |
| Authentication | Per-run, short-lived, store-bound token minted from the grant. Mutual TLS between runtime and gateway |
| Authorization | Tool allowlist per agent spec version, then FGA of the granting user, plan gate, tier. Deny by default |
| Validation | JSON-schema on arguments; reject unknown fields; bound list sizes and amounts; no free-form URLs |
| Risk class | Each tool tagged R0 to R3; the class feeds the Policy Engine and the audit severity |
| Idempotency | Gateway attaches an operation identity per call and reconciles on timeout by reading state, because handlers do not all support `Idempotency-Key` [V] |
| Rate and concurrency | Per tenant, per agent, per tool; burst caps on writes |
| Modes | `live`, `sandbox`, `dry-run`. Same tool contract, different backend (4A.6) |
| Observability | Every call logged with run id, spec version, args hash, decision, result code. Sensitive args masked |
| Third-party MCP servers | Not allowed in v1. If ever added, only through the gateway with an allowlist and egress control |

Notes mention an existing `mcp-gateway` and `mark8ly-mcp` tenant [N]; verify before building (Q3).

### 4A.6 Sandbox

Purpose: prove an agent version behaves correctly **before** it can touch a real store, and keep proving it on every change.

| Element | Design |
|---|---|
| Sandbox store | Isolated tenant with synthetic data, plus optional **anonymised snapshot** of the merchant's own store (names, emails, addresses, phones replaced; amounts, statuses and timelines preserved) |
| Backend | Separate marketplace-api instance and database, or a reserved sandbox tenant mode. Repo already has a `mode` package and `handlers/testroutes` [V names only; verify what they do] |
| External services | Payment gateways in test mode (Stripe, Razorpay, Cashfree provide test environments), carriers mocked or on their test endpoints, email and push captured to an outbox the tester can read, never sent |
| Time control | Simulated clock to test "day 5 review request" and return windows |
| Event replay | Replay recorded order, return, ticket and exception sequences, including adversarial ones (injection in order notes, contradictory policy, duplicate events) |
| Modes | **Simulate** (no side effects, proposals only), **Sandbox-act** (acts on sandbox store), **Shadow** (on the live store: reads real events, proposes but never executes, compare with what the human did) |
| Network | No route from sandbox to production data. Separate credentials, separate gateway tenant |
| Output | A report: scenarios run, expected versus actual actions, policy citations, cost and latency, guardrail hits |

### 4A.7 Agent spec, skills and instructions

**Spec.** The agent is a versioned, declarative document, immutable once published, content-hashed and signed. Draft shape:

```yaml
agent: order-autopilot
version: 7
owner: tenant:acme / user:...
triggers: [order.placed, shipment_exception, return.requested]
instructions:
  persona: "Concise, friendly, merchant tone from brand guide"
  rules: ["Never promise refunds", "Cite policy for any return decision"]
skills: [evaluate-order-risk, ship-order, handle-delivery-exception]
tools: {allow: [orders.read, orders.confirm, shipments.create, shipments.pickup], deny: [orders.refund]}
autonomy: {orders.confirm: auto, shipments.create: approve, messages.customer: draft}
limits: {max_label_cost_inr: 200, max_actions_per_run: 8, quiet_hours: "22:00-07:00"}
knowledge: [policy.returns, policy.shipping, brand.tone]
models: {plan: reason-deep, classify: fast-classify, draft: draft-quality}
evals: suite: order-autopilot-v7
```

**Skills.** A skill is a reusable package: instructions, a tool subset, required knowledge, worked examples, and its own eval cases (for example `handle-delivery-exception`, `evaluate-return`, `triage-ticket`, `draft-campaign`). Platform-authored skills are curated and signed; tenant-authored skills (later) are sandbox-only until reviewed. Skills keep prompts small, since an agent loads only the skills it declares.

**Instruction layers.** Immutable platform system rules (safety, injection handling, refusal of out-of-scope actions) then tenant brand and policy then agent spec instructions then skill instructions then run context. Customer text is data in a separate channel, never merged into instructions.

**Merchant editing.** Merchants edit through guided forms and plain-language fields. They do not edit raw prompts at launch (Q6). A change creates a new version and goes through the release pipeline.

### 4A.8 Release pipeline

```
Draft -> Static checks -> Sandbox run -> Eval gates -> Human review -> Publish -> Shadow/Canary -> Live -> Monitor -> (Rollback)
```

| Stage | Gate |
|---|---|
| Static checks | Spec schema valid; tools within the granting user's permissions; no deny-listed tool; limits present; knowledge sources exist; no secret in text |
| Sandbox run | Scenario suite executes with no unexpected side effects |
| Eval gates | Thresholds on: correct action, **policy conformance**, citation present, refusal of unsafe requests, injection resistance, cost per run, latency. Regression versus the previous version must not worsen |
| Human review | Owner or admin signs off with the report. Higher-risk specs (refund proposals, bulk messaging) need a second reviewer |
| Publish | Immutable version. Previous version retained for rollback |
| Shadow then canary | Shadow for a period on the live store, then enable T3 actions only for a small share of events or low-value orders |
| Monitor | Approval rate, edit rate, error rate, guardrail hits, cost, drift from eval baseline. Auto-pause on threshold breach |
| Rollback | One click to the previous version; in-flight runs finish or are cancelled per policy |

Any change to model alias mapping, a skill, a knowledge source type, or a policy that an agent depends on re-triggers the eval gate for affected agents.

### 4A.9 Human in the loop

| Pattern | When |
|---|---|
| Approve | Exact action proposed (refund, label, cancel, campaign send). Default for R2 and R3 |
| Review draft | Customer-facing text, product copy, policy pages |
| Escalate | Low confidence, no policy found, conflicting policy, guardrail hit, repeated failure, VIP customer, amount above cap |
| Spot-check | Sampled review of auto actions (for example 5%), feeding promotion decisions |
| Dual control | Two approvers for large refunds, role or billing changes, publishing a high-risk spec |
| Takeover | Merchant can take over a run mid-way; agent stops and hands context over |
| Kill switch | Per agent, per store, per tenant, and platform-wide. Pausing stops new runs and cancels queued actions |
| Feedback | Edits and rejections captured with reason; proposed as memory or spec suggestions, never auto-applied |

Approvals expire; an expired approval never executes silently. Approver identity and the exact payload hash are stored so the executed action matches what was approved.

### 4A.10 Security architecture

| Layer | Controls |
|---|---|
| Identity | Workload identity for services; per-run scoped token; agent actor type in audit; no shared service credential with broad scope |
| Network | Runtime in a private network; egress allowlist to gateway, providers, and MCP gateway only; sandbox on a separate network with no production route |
| Secrets | OpenBao for provider credentials and signing keys; model never sees any secret; tool results scrubbed of secrets and card data |
| Prompt injection | Untrusted-data channel; input screening; typed outputs only; policy engine and MCP gateway re-validate everything the model proposes; no tool that fetches arbitrary URLs or executes code; the model cannot add tools to its own allowlist |
| Confused deputy | Tool calls authorised against the granting user and the specific store, not the agent's broad identity |
| Data | PII minimisation before the model; masked logs; per-tenant encryption keys for memory and index where feasible; retention and delete flows covered by tenant purge |
| Supply chain | Specs and skills signed and hash-pinned; model aliases changed only through reviewed config; dependency scanning on the runtime image |
| Abuse and cost | Per-tenant quotas; anomaly alerts on spend, action rate, refund rate; auto-pause |
| Audit | Immutable run trace: prompt hash, retrieved chunk ids and policy versions, tool calls, decisions, approver. Exportable per tenant |
| Compliance | Residency, DPA with each model provider, DPIA before launch, red-team before each autonomy expansion |

---

## 4B. Integrated system design [P]

This section puts Mark8ly at the centre and shows the whole system in one place: what is deployed, who owns which data, which calls are synchronous, how each kind of request travels, and what breaks when something fails. The interactive version is the **System design** tab in `architecture.html`.

### 4B.1 Ground truth about the platform today

| Fact | Source |
|---|---|
| Production runs on **AWS, region ap-south-1**; development is a separate AWS account. Login uses **Cognito** | `docs/cli/aws-release.md` [V] |
| Older GKE and GIP notes are marked historical in the CLI docs. Workspace-level rules still describe GKE, so treat that as stale for Mark8ly until confirmed | `docs/cli/*.md` [V] |
| Core services in the monorepo: `marketplace-api`, `auth-bff`, `platform-api`, `otto`, plus smaller `payment`, `products`, `customers`, `coupons`, `tax`, `categories` | `services/` [V] |
| Authorization is OpenFGA; data is Postgres; payments via Stripe, Razorpay, Cashfree, PayPal; carriers Delhivery, ShipEngine, NinjaVan; email SendGrid | code and docs [V] |
| Deploys go through GitHub Actions with a production reviewer gate | `docs/cli/aws-release.md` [V] |
| **Not verified:** the AWS compute type (ECS, EKS or other), the queue technology, and where secrets live in AWS | gap |

Consequence: Bedrock is the natural primary model provider (same cloud, same IAM), Vertex is the second provider, and calling Vertex from AWS needs a federated identity and an egress rule. This resolves most of Q8, pending confirmation of the compute type.

### 4B.2 Context diagram

```
 Actors                  Mark8ly core (existing)                Agent platform (new)                 AI plane (new)
 ------                  -----------------------                -------------------                  --------------
 Merchant  --HTTPS-->  auth-bff + Cognito                      Agent Studio API  <----------------> Spec + Skills registry
 (web/mobile/CLI)       marketplace-api  <--tool calls---------  Event Router --> Run queue          MCP Gateway  --> marketplace-api
 Customer  ---------->   |  Postgres  OpenFGA                   Run workers (orchestrator,          LLM Gateway --> Guardrails
 (storefront, chat)      |  outbox + order timeline               planner, policy engine)              |--> Amazon Bedrock (primary)
 Carriers, payments --->  webhooks                                Approval service                    |--> Google Vertex AI (fallback)
 Scheduler (cron)  ----> (cron jobs)                              Agent DB (runs, approvals)        Retrieval --> Tenant index (pgvector)
 Email/push/WhatsApp <--  notifications + push                    Release manager + Eval harness      Ingestion --> Policy store

 Sandbox (isolated): sandbox marketplace-api + synthetic DB + test-mode gateways + captured email
 Cross-cutting: observability, secrets, audit
```

### 4B.3 Deployable units

Start with five deployables plus the sandbox stack. Split further only when scale or ownership demands it.

| Unit | Contains | Scales on | State | Why separate |
|---|---|---|---|---|
| `agent-api` | Agent Studio API, approval service, spec and skills registry, release manager | request rate (merchant UI) | Agent DB | Merchant-facing, low volume, needs strong authz |
| `agent-worker` | Event router consumer, orchestrator, planner, policy engine library | queue depth | none (state in Agent DB and queue) | Bursty, CPU and wait bound, safe to scale to zero or many |
| `llm-gateway` | Provider adapters, guardrails, budget, cache, routing | model call concurrency | counters in a fast store | Holds provider credentials, a different trust zone from workers |
| `mcp-gateway` | Tool catalogue, token minting, allowlist, schema, rate limits | tool call rate | rate counters | The only holder of run-scoped tokens, enforces authority |
| `knowledge` | Retrieval service and ingestion workers | query rate, ingest backlog | Tenant index | Heavier compute, independent release cycle |
| Sandbox stack | Sandbox marketplace-api, synthetic DB, mock gateways | on demand | own DB | Hard isolation from production |

The policy engine is a library inside `agent-worker` **and** enforced again inside `mcp-gateway`. Two independent checks mean a bug in the worker cannot execute a forbidden call.

Language: the workspace rule for AI agents is Python on the ADK base image for the worker. Gateways are a latency and concurrency hot path, so Go (matching the rest of the monorepo) is a reasonable choice for `mcp-gateway` and `llm-gateway`; this is a preference to confirm, not a requirement.

### 4B.4 Data ownership

| Data | Owner | Store | Others access it by |
|---|---|---|---|
| Orders, products, customers, shipments, store settings, pages, outbox | marketplace-api | existing Postgres | MCP Gateway through admin routes only |
| Identity, sessions | auth-bff and Cognito | existing | token validation |
| Roles | OpenFGA | existing | FGA check calls |
| Agents, versions, grants, runs, steps, approvals, memory, eval runs | agent platform | **its own Postgres database** | agent-api and agent-worker only |
| Tenant knowledge chunks and policy settings | knowledge service | Agent Postgres with pgvector and row-level security (Q7) | Retrieval service only |
| Model credentials, signing keys | secrets store | per workspace rules | gateways only |

Rules: the agent platform never reads or writes core tables directly and never shares a database with core. Every table carries `tenant_id` and `store_id`; row-level security is enforced on top of service-side filters. Schema changes follow the owning repository's schema policy; the workspace rule places SQL in `tesserix-k8s`, which may need to be reconciled with the AWS-era layout (confirm).

### 4B.5 Sync versus async boundaries

| Path | Mode | Reason |
|---|---|---|
| Merchant UI to agent-api | sync | user is waiting |
| Worker to llm-gateway, mcp-gateway, retrieval | sync, with deadlines | the run needs the result to continue |
| Core outbox to Event Router to run queue to worker | **async, at least once** | decouples order checkout from agent speed. The customer's checkout must never wait on or fail because of an agent |
| Approval to run resume | async | a human may take hours |
| Ingestion, evals, digests | async | background |
| Notifications | async | best effort with retry |

The queue is a durable, per-tenant fair queue. The technology is open; on AWS, SQS (FIFO or standard with dedupe keys) is the obvious candidate. The existing outbox publisher is a watermark mechanism today [V], so the Event Router needs either its own cursor on `outbox_events` or a fan-out published from the same transaction. Duplicate events are expected and removed by the dedupe key.

### 4B.6 Contracts to define before coding

1. **AgentEvent** `{event_id, kind, tenant_id, store_id, ref{type,id}, occurred_at, dedupe_key, schema_version}`.
2. **Run record** `{run_id, agent_id, spec_version, trigger, policy_versions[], retrieved_chunks[], model_aliases[], steps[], status, cost}`.
3. **Tool call envelope** `{run_id, tool, args, risk_class, operation_id, tier_required, citations[]}` and a result `{status, code, data, retryable}` with stable error codes (never branch on message text).
4. **Approval** `{approval_id, run_id, payload_hash, summary, evidence[], expires_at, approver, decision}`.
5. **Agent spec** schema (see 4A.7), versioned and signed.
6. **Model gateway request** `{alias, messages, response_schema, tenant_id, run_id, budget}`.
7. **Operation registry** shared by web, mobile, CLI and agents, as the CLI design already proposes [V].

### 4B.7 How each request travels

Seven flows are modelled step by step in the System design tab. Summary of each:

| Flow | Path in one line |
|---|---|
| F1 Order placed, autopilot | checkout, API and DB transaction with outbox row, Event Router, run queue, worker, retrieval and MCP reads, LLM Gateway, policy engine, allowed calls through MCP Gateway to the API, risky ones to approval |
| F2 Approval round trip | merchant taps approve, auth-bff session, Studio verifies permission and payload hash, run resumes on the queue, policy re-evaluated at execution time, MCP Gateway executes, audit |
| F3 Merchant asks the agent | chat message, run in answer mode with live reads, streamed reply, any proposal becomes an approval card |
| F4 Policy publish to knowledge | page published, `page.published` event, ingestion chunks and embeds through the gateway, tenant index updated, affected agents re-evaluated |
| F5 Agent publish | draft spec, static checks, eval harness replays scenarios on the sandbox through the MCP Gateway in sandbox mode, report, human review, signed publish, shadow mode |
| F6 Scheduled digest | cron tick, router, worker, read tools, summarise through the gateway, send through notifications |
| F7 Outage and kill switch | provider timeout, breaker opens, Vertex fallback, metric breach auto-pauses an agent, merchant kill switch cancels queued runs and revokes tokens |

Key properties of every flow: the run identity (tenant, store, agent, spec version) is fixed at the start and carried everywhere; the model only proposes; the policy engine and the MCP Gateway independently decide; the core API still enforces roles, plan gates and state machines; everything lands in audit.

### 4B.8 Failure behaviour per dependency

| If this fails | Effect | Behaviour |
|---|---|---|
| Bedrock | Model calls fail | Breaker opens, retry on Vertex with the same prompt. Both down: runs degrade to rules-only plus a T0 notification to the merchant. No action is taken on a guess |
| Vertex | None while Bedrock is healthy | Alert on lost redundancy |
| LLM Gateway | No model calls | Rules-only path continues for deterministic triggers; others queue |
| Guardrails | Cannot screen | **Fail closed**: no model call or no action proceeds |
| Retrieval or index | No policy context | Policy-dependent actions escalate to the merchant; others continue |
| MCP Gateway | No tool access | Runs pause, queue holds, merchant sees "agent paused" |
| marketplace-api | Tool calls error | Retry only after reading state, with operation identity; then pause and alert |
| Agent DB | No run state | Fail closed: no new runs start; in-flight runs stop at the next step |
| Run queue backlog | Delay | Per-tenant fairness and oldest-first; shed low-priority triggers (digests) first; surface "delayed" to merchants |
| Event delivered twice | Duplicate run | Dedupe key drops it; tool calls carry operation identity |
| Approval ignored | Stale proposal | Expires and never executes silently |
| Core order flow | Must never depend on agents | Agents are consumers only; an outage here cannot block checkout |

### 4B.9 Capacity: what to measure, not guess

I have no traffic numbers, so the design states the formula instead of a figure. Sizing needs: peak orders per minute across all tenants, agent-triggering events per order, average and p95 model calls per run, tokens per call, tool calls per run, approval wait time, number of active agents, knowledge corpus size per tenant. Then: worker concurrency is bounded by model-call concurrency and provider quotas, so request provider quota increases early, and per-tenant limits protect other tenants. Latency budgets are per hop and verified end to end with load tests; they are not summed from per-hop p99s.

### 4B.10 Environments

Local (docker compose, fake model provider returning scripted responses), sandbox (isolated stack, real models, test-mode externals), development AWS account, production AWS account with the existing GitHub reviewer gate. The model gateway has a `replay` provider that serves recorded responses so evals are cheap and deterministic.

### 4B.11 Build order

1. Contracts and the operation registry (4B.6). Nothing else is stable without them.
2. `mcp-gateway` with read tools, the `agent` actor type in audit, and run-scoped tokens.
3. `llm-gateway` with Bedrock first, then Vertex, guardrails, metering, replay provider.
4. Agent DB, Event Router with dedupe, run queue, `agent-worker` for T0 only (daily digest as the first real agent).
5. Knowledge: ingestion, tenant index, structured policy settings, citation contract.
6. Sandbox stack and eval harness, then the release pipeline.
7. Approval service and `agent-api` UI, then order autopilot at T2.
8. Bounded T3 autonomy, shadow and canary, trust dashboard.

### 4B.12 Decisions to record (ADRs)

Compute and queue technology on AWS; one agent database versus per-tenant isolation; vector store; gateway language; build versus adopt for the LLM gateway; policy-engine placement (worker library plus gateway); tenant data residency and provider terms.

---

## 5. Scenario catalogue

Risk class: **R0** read only, **R1** reversible internal write, **R2** customer-visible or costly, **R3** money, identity, or irreversible.

### 5.1 Orders and fulfilment (wedge)

| Trigger | Agent does | Actions | Risk | Default tier |
|---|---|---|---|---|
| `order.placed` | Checks payment status, stock, address completeness, risk signals (first order, high value, mismatched geo, repeat failed payments) | read order, customer, inventory | R0 | T0 |
| Order paid and clean | Confirms the order | `POST orders/:id/confirm` | R1 | T3 |
| Order flagged | Holds and asks merchant with evidence | notification + approval | R1 | T2 |
| Confirmed | Picks carrier from store shipping zones and rules, builds shipment | `POST orders/:id/shipments` (label purchase costs money) | R2 | T2 then T3 under a spend cap |
| Label ready | Schedules pickup, emails label to warehouse contact | `pickup/schedule`, `label/email` | R1 | T3 |
| Shipment in transit | Syncs tracking, updates customer timeline | `tracking/refresh` | R1 | T3 |
| `shipment_exception` | Reads carrier message, decides retry, re-address, or RTO, drafts customer message | draft + approval | R2 | T1/T2 |
| Delivered | Sends review request after N days; closes order | campaign/transactional email | R2 | T2 |
| Customer asks "where is my order" | Answers from tracking data | ticket reply | R2 | T1 |
| Cancel request, unshipped | Cancels, restocks, refunds | `cancel` (refund saga) | R3 | T2 |

### 5.2 Returns and refunds

| Trigger | Agent does | Risk | Default tier |
|---|---|---|---|
| `return.requested` | Checks return window, item condition notes, customer history, value | R0 | T0 |
| Within policy, low value | Proposes approve and pickup | R2 | T2 (T3 optional under cap) |
| Outside policy or high value | Drafts decline or partial offer with reasoning | R2 | T1 |
| Return received | Proposes refund via coordinator (split across gift card and gateway) | R3 | T2 |
| Refund stuck or gateway mismatch | Detects via sweeper signals, alerts with cause | R0 | T0 |

### 5.3 Inventory and catalog

| Trigger | Agent does | Risk | Tier |
|---|---|---|---|
| `low_stock` notification | Estimates days of cover from sales velocity, drafts reorder note, alerts | R0/R1 | T0/T1 |
| Stock zero on best seller | Suggests hide or "notify me" capture, flags open carts | R1 | T2 |
| New product with photo only | Drafts title, description, tags, SEO fields, category | R1 | T1 |
| CSV import job errors | Explains each error row in plain language, proposes a corrected file | R0 | T0 |
| Slow movers | Suggests markdown or bundle, drafts coupon | R2 | T1/T2 |
| Missing images, alt text, variants | Audits catalog quality, lists fixes | R0 | T0 |

### 5.4 Customers and marketing

| Trigger | Agent does | Risk | Tier |
|---|---|---|---|
| Abandoned cart (recovery email event exists) | Chooses timing and incentive within coupon limits | R2 | T2 |
| Repeat buyer thresholds | Tags VIP, adds to segment, suggests loyalty adjust | R1 | T3 tags, T2 loyalty |
| Win-back | Builds segment, drafts campaign, respects monthly email quota (plan gate) | R2 | T1/T2 |
| Suspected fraud customer | Proposes block with evidence | R3 | T2 |
| Gift card issues | Reconciles balance anomalies | R0 | T0 |

### 5.5 Reviews and support

| Trigger | Agent does | Risk | Tier |
|---|---|---|---|
| `review_submitted` | Classifies sentiment and spam, proposes approve or reject, drafts reply, escalates negative ones | R2 | T1/T2 |
| New ticket | Triage priority, find the order, draft reply with facts | R2 | T1 |
| Customer chat (Otto, when re-enabled) | First-line answers from policy and order data, hands off with summary | R2 | T1/T2 |

### 5.6 Store health and insights

| Trigger | Agent does | Risk | Tier |
|---|---|---|---|
| Daily 8am local | Digest: yesterday's sales, orders needing action, risks, 3 suggestions | R0 | T0 |
| Weekly | Trend report, best and worst products, channel and coupon performance | R0 | T0 |
| Domain not verifying | Reads status, explains the exact DNS record that is wrong | R0 | T0 |
| Payment provider test fails or webhook silence | Alerts early, with the likely cause | R0 | T0 |
| Plan quota nearing (emails, images, stores) | Warns before blocking, shows upgrade preflight | R0 | T0 |
| Subscription drift | Surfaces reconciliation findings | R0 | T0 |
| Unusual admin activity in audit log | Flags new sessions, many failed logins, role changes | R0 | T0 |

### 5.7 Setup

| Trigger | Agent does | Risk | Tier |
|---|---|---|---|
| New store, setup incomplete | Walks the merchant through the checklist (`setupprogress` exists [V]), drafts pages (about, shipping, returns policy), proposes theme and tax setup | R1 | T1 |
| Merchant says "add 40 products from this sheet" | Maps columns, validates, runs CSV import, reports | R1 | T2 |

---

## 6. Order walkthrough (the example you asked for)

A customer places order #1042 for INR 2,499, prepaid via Razorpay.

1. **Event.** `order.placed` is written to the outbox in the order transaction. Trigger Router creates a run for the store's "Order Autopilot" agent. Dedupe key `order.placed:1042`.
2. **Understand.** Agent reads the order, customer history (first order, no prior returns), inventory (all lines in stock), payment status (`paid`), address (complete, pincode serviceable).
3. **Decide.** Rules pass: paid, in stock, under the store's auto-confirm limit, not flagged. No LLM call needed.
4. **Act.** Confirm order (pending to confirmed, legal). Audit row with actor `agent`, agent id, run id.
5. **Ship.** Chooses Delhivery for that pincode from the store's shipping zones. Label purchase has cost, so under Balanced mode it goes to the approval queue: "Buy Delhivery label, est. INR 62, pickup tomorrow 11am." Merchant taps approve on mobile.
6. **After approval.** Create shipment, schedule pickup, email label to the packing contact. Customer receives the shipped notification.
7. **Track.** Tracking sync updates the timeline. On `shipment_exception` ("customer unavailable"), the agent drafts a message to the customer asking for a better time, and queues it for approval (customer-visible).
8. **Deliver.** On delivery, the agent schedules a review request for day 5 and closes the loop.
9. **Digest.** Next morning the merchant sees: "Handled 14 orders. 2 need you: one flagged address, one delivery exception."

If the customer instead requests a return on day 3, the return flow in 5.2 takes over, and the refund goes through the existing coordinator, which stays the only thing that moves money.

---

## 7. Merchant UX

Design principles [P]: the merchant is delegating, not programming. Show *what the agent did and why*, make every action reversible or approvable, and make it fast to correct.

Journeys (all mocked in `architecture.html`):

1. **Create an agent.** Pick a template (Order Autopilot, Returns Assistant, Inventory Watcher, Support Triage, Daily Digest, Marketing Assistant), set scope (store, domains), set autonomy per action class with plain-language labels, set limits (max refund, max label cost, quiet hours), then **dry run on last 20 real orders** and see what it would have done before enabling.
2. **Approval inbox.** One queue across web and mobile push. Each card: what, why, evidence, exact effect, approve, edit, reject. Batch approve for low-risk sets.
3. **Run timeline.** For any order, product, or ticket: "Agent did X at 10:02 because Y", with tool calls and the policy decision. One-click undo where the domain allows it.
4. **Digest and chat.** Daily digest in app and email. Ask the agent in plain language ("which orders are late?"); it answers from live data, and proposes actions through the same approval path.
5. **Trust dashboard.** Actions per agent, approval rate, rejection reasons, money moved, errors, cost. Pause or kill switch at agent and store level.
6. **Teach.** When a merchant edits or rejects, offer "remember this" so tone and policy learn from corrections.

Where it lives in the admin app [V for structure]: a new top-level section next to `marketing` and `support` in `apps/admin/app/(admin)/`, plus a pending-approval badge in the shell and push through the existing push-token and notification channels.

---

## 8. Safety, security, and trust

| Risk | Control |
|---|---|
| **Prompt injection** via customer-controlled text (names, order notes, review text, ticket body, return reasons) | Treat all such text as untrusted data in a separate channel; the planner can only emit typed tool calls; policy engine decides, not the model; no tool accepts arbitrary URLs; strip and flag instruction-like content |
| **Cross-tenant leakage** | Run-scoped token bound to tenant and store; tenant-partitioned memory and vector indexes; `x-tenant-id` set by the gateway only, never by model output; cross-tenant test in CI |
| **Runaway cost or loops** | Per-run step, token, and time budgets; per-tenant daily caps; circuit breaker per agent; plan-tiered quotas |
| **Wrong money movement** | Refunds and label purchases T2 by default; hard caps; refunds only via the existing coordinator; two-person rule optional for large amounts |
| **Duplicate actions** | Dedupe keys on events; operation identity per tool call; check-then-act against state machine; on timeout, read state before retry |
| **PII exposure to the model** | Minimise: send only fields needed; redact card and secret data (never present); no provider keys in context; log prompts with PII masking; retention policy and tenant delete flow (`tenantpurge` exists [V]) must cover agent tables |
| **Over-trusting the agent** | Dry run before enable; autonomy ramps with measured approval rate; visible kill switch |
| **Loss of explainability** | Every run stores inputs, tool calls, policy decisions, and outputs; audit rows with actor `agent` |
| **Vendor and region** | LLM provider data-handling and residency to be confirmed per market (Q2) |

Plan and pricing hooks [P]: add `agents` features to the plan matrix (number of agents, runs per month, autonomy ceiling, tools allowed) so packaging is enforceable by the same `plangate` mechanism.

---

## 9. Delivery plan [P]

| Phase | Scope | Exit evidence |
|---|---|---|
| 0 Foundations | `agent` actor type in audit, grant model, **LLM Gateway with Bedrock and Vertex adapters and failover**, **MCP Gateway** with 10 read tools, event fan-out from outbox, **spec registry with versioning**, kill switch | Cross-tenant denial tests, replay and dedupe tests, grant intersection matrix, provider failover test, spec immutability test |
| 0.5 Knowledge and sandbox | Policy ingestion and tenant-partitioned retrieval, structured policy settings, citation contract, **sandbox store with captured email and test-mode gateways**, eval harness | Retrieval never crosses tenants, policy conformance eval, no sandbox route to production |
| 1 Observe | Daily digest, low-stock watcher, store health checks; T0 only | Digest accuracy against dashboard report, no write scopes in code path |
| 2 Draft and approve | Approval queue, order autopilot with T2 label purchase, support and review drafts | Approval round-trip on web and mobile, idempotency and timeout reconciliation tests |
| 3 Bounded autonomy | T3 for confirm, tracking sync, tagging, with limits; dry-run simulator; trust dashboard | Measured approval rate and error rate thresholds, per-tenant cost caps proven |
| 4 Expand | Returns assistant, marketing assistant, catalog assistant, chat, templates marketplace | Per-domain evals, red-team on injection |

Do not skip the evaluation step: build a replayable set of real (anonymised) orders, returns, and tickets and score each agent against expected actions before widening autonomy.

Workspace constraints that apply when building [V from workspace `CLAUDE.md`]: agent services start from `ghcr.io/tesserix/base-python-adk-3.13:<date>`; schemas in `tesserix-k8s` only; secrets in OpenBao; deploy through ArgoCD only; builds and deploys are run by the owner, not by the assistant.

---

## 10. Open questions (owner decisions)

- **Q1. First wedge.** Order-to-delivery autopilot plus daily digest is my recommendation. Do you agree, or is returns or support more painful for current merchants?
- **Q2. LLM provider and data residency.** Which provider, and is any market restricted (India-only data, EU)?
- **Q3. Reuse the SLM stack?** My notes mention slm-router, mcp-gateway and a `mark8ly-mcp` tenant. Is that the intended base, or do we start clean on ADK?
- **Q4. Pricing.** Included runs per plan, or usage-based credits?
- **Q5. Channels.** Is WhatsApp for approvals and digests in scope (high value in India), or email and push first?
- **Q6. Merchant-authored vs template-only agents** at launch. I suggest templates with tunable limits first.
- **Q7. Vector store.** Postgres + pgvector with row-level security (my recommendation) versus managed Bedrock Knowledge Bases or Vertex Vector Search.
- **Q8. Compute and queue on AWS.** Production is AWS ap-south-1 with Cognito per `docs/cli/aws-release.md` [V], so Bedrock is primary and Vertex needs federated identity. What is the compute type (ECS, EKS or other), and is SQS acceptable for the run queue?
- **Q9. Sandbox data.** Are merchants comfortable with an anonymised snapshot of their own store for testing, or synthetic data only?
- **Q10. Review authority.** Who may publish an agent version: owner only, or admin too? Which specs need two reviewers?

---

## 11. Evidence index

`services/marketplace-api/internal/`: `order/status.go`, `order/events.go`, `outbox/models.go`, `outbox/publisher.go`, `notification/models.go`, `pushevents/publisher.go`, `plangate/matrix.go`, `apikeys/scopes.go`, `audit/models.go`, `authz/*_roles.go`, `idempotency/models.go`, `orderrefund/*`, `shipmentcancel/*`, `refund/service.go`, `reconciliation/reconciler.go`, `ottobridge/bridge.go`, `payment/*`, `shipping/*`, `handlers/admin/routes.go`, `handlers/webhooks/delhivery_webhook.go`, `cmd/*-cron`.
Docs: `docs/architecture.md`, `docs/cli/design.md`, `docs/otto-disabled.md`.
Admin routes: `apps/admin/app/(admin)/*`.

Not inspected deeply: inventory deduction internals, storefront checkout flow, mobile apps, tenant-service onboarding beyond `docs/architecture.md`. Findings above about those areas are inferred from route names and docs and should be checked before implementation.
