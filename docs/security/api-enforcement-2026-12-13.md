# Shared API enforcement and historical log cleanup

This follow-up closes the implementation gaps recorded in the
[initial review](api-readiness-2026-12-12.md). Merge/deployment and deletion
acceptance must be recorded separately; the presence of this code does not prove
that a live target has been updated or that historical data has been erased.

## WAF ownership and coverage

The application SST stack owns dedicated edge and Cognito ACLs in each account.
Every SST CDN, the custom-domain distribution and both user pools attach to these
ACLs. Other products keep their foundation-owned ACLs unchanged. Managed reputation,
known-bad-input, core and SQL injection groups enforce their own blocking actions.
The existing `SizeRestrictions_BODY` count override remains: legitimate JSON imports
and product edits exceed that managed rule's 8 KiB threshold. Application body limits
still apply. This is an explicit size exception, not a count-only ACL.

The edge also enforces the 2,000-request/IP/five-minute abuse rule. Cognito has an
independent 300-request/IP/five-minute rule. AWS edge rate detection is approximate;
it does not replace the application's atomic per-identity quotas. Request sampling
is disabled and no payload-logging destination is created.

Next.js function URLs remain publicly routable, but middleware rejects dynamic/API
requests without a CloudFront-generated origin proof. A dedicated 64-character
random proof is persisted in SSM SecureString and fetched at runtime by the existing
application loader and origin-request Lambda@Edge function. Its cache lasts
at most five minutes; concurrent cold requests coalesce one lookup. Lookup failure
returns a safe 503 rather than forwarding an unproved request. The SSM deadline is
eight seconds within a ten-second, 512 MiB origin-request function; this covers the
observed cross-region cold start while retaining a bounded failure. The proof is never
embedded in deployed function source, a plain Lambda environment variable or a public
frontend setting. It must not be logged. The proof
is shared only within one stage. Existing static/image middleware exclusions remain;
this proof protects application/API routes, not direct image-optimizer invocations.
CloudFront overrides viewer identity headers and Lambda@Edge overrides the proof; incoming copies
cannot choose the quota identity. The API trusts the viewer header only from explicitly
trusted adapter peers behind its IAM-authenticated function URLs.

First adoption publishes the proof with enforcement disabled, waits for the full
CloudFront deployment, then enables the origin guard in a second deployment. An SSM
status marker prevents subsequent deployments from disabling it again. Migration
from a legacy viewer proof first attaches the runtime proof through a targeted
CloudFront deployment while retaining existing viewer-function code, then removes
the embedded proof. A readiness marker depends on all protected distributions. The stage is
not marked deployed until enforcement succeeds. The origin-request association sets
`includeBody=false`, so original request bodies
remain untouched and avoid the 1 MiB limit of automatic Lambda@Edge body signing.
The published ZIP uses the existing `*EdgeFn*` regional policy exception and does not
create a US East SST bootstrap parameter or asset bucket. This adds edge invocation
cost and a bounded regional SSM lookup on cold cache fills.

## Quota consistency and failure behavior

An on-demand, encrypted DynamoDB table is separate for development and production.
Runtime IAM grants only GetItem/PutItem on that table. Strongly consistent reads and
version-conditional writes coordinate independent processes; a new instance or rollout
does not reset the allowance. Token buckets cover IP, user, tenant-promo and API-key
policies. IP policies are scoped by method and registered route template; user,
tenant-promo and API-key policies aggregate across their protected routes. Named
sliding windows cover public journal subscriptions and backend onboarding checks.
The onboarding server action separately shares its per-visitor sliding window.

Operations have a 300 ms deadline, one AWS SDK attempt and at most 16 conditional
conflict retries. Failure never switches a deployed request to a fresh local budget.
Token middleware returns a safe 503 for dependency failure and 429 with retry guidance
for quota exhaustion. Existing sliding-window handler error contracts remain 429 on
failure. Local, unconfigured development retains bounded in-memory implementations.
AWS Lambda or `RATE_LIMIT_REQUIRE_SHARED=true` refuses startup without the table.
Worker configuration requires shared storage as well.

Table identities are SHA-256 digests of policy and identity; plaintext IPs, email,
credentials and request payloads are not written there. Digests are pseudonymous,
**not anonymous**. Least-privilege access and encryption still apply. Logical expiry
is one full refill horizon (at least a minute) for token buckets, up to 24 hours for
the configured tenant-promo policy; sliding windows expire after their duration.
DynamoDB physical TTL deletion is asynchronous and can lag logical expiry. Expired
items are treated as empty even before AWS removes them. Deleting a bucket early
would reset its allowance and is not a cleanup mechanism.

The CLI uses Go 1.27.5 and normal release numbering. Production promotion allocates
the next stable version when CLI or release-script sources change. It reuses the
published CLI only when those source trees are identical; API-only changes do not
require a new CLI version.

## Shared runtime diagnostics

Signed-fetch refusal diagnostics keep a static event and status. Raw URL paths,
upstream refusal bodies and arbitrary HTTP methods are not logged. Runtime startup
failures expose a generic writable Error without the private provider message or
cause, and reset initialization so a later attempt can recover. The original
upstream response remains available to its authorized caller.

## Historical CloudWatch purge

`scripts/security/historical-logs.py` defaults to a metadata-only plan. It cannot read
log messages. It accepts only the verified account, Mumbai region and exact Mark8ly
Lambda/ECS log-group prefixes for the selected stage. The plan captures group names,
retention, encryption metadata and stream identifiers/timestamps so the empty stream
structure can be recreated. It intentionally does not archive personal log contents.
Purge is irreversible for those contents.

The initial production inventory for cutoff `2026-12-12T22:21:42Z` identified 2,095
inactive streams across 16 groups and one older stream still receiving data. That
active stream is excluded. Retire old workers through the deployment, wait for final
log ingestion and generate a final plan for any remaining historical streams.
Do not delete an active writer's stream. New streams and newer ingestion are excluded.
The apply operation pins the exact reviewed file SHA-256 and rechecks ingestion before
any deletion. CloudWatch does not provide atomic conditional deletion: only run this
against retired writers. Partial failures are resumable with the same approved plan;
already-absent streams are ignored. The workflow's optional `approved_plan_run` input
downloads that prior metadata artifact for an exact-digest resume; it never enlarges
the reviewed target list.

Example read-only plan:

```sh
python3 scripts/security/historical-logs.py \
  --stage production --profile tesserix-production \
  --cutoff 2026-12-12T22:21:42Z --plan /tmp/mark8ly-historical-production-plan.json
```

Execution additionally requires `--apply-sha256 REVIEWED_DIGEST` and an authenticated
identity authorized to delete the named streams. The local production ReadOnly role
cannot perform it. The `Purge Mark8ly historical logs` workflow regenerates the plan, refuses a different
digest and uploads the metadata as a private 14-day artifact before deletion. Named
owner approval and the production environment review gate govern execution through
the existing GitHub OIDC deploy role. No local privilege escalation is needed.
Log groups, retention/configuration, customer/application records, audit tables,
CloudTrail and other products remain outside this operation. Thirty-day retention
is retained; changing retention is not evidence of immediate purging.

This plan covers the discovered CloudWatch stores only. It does not assert deletion
from historical third-party collectors, traces, exports or backups. Verify any such
destinations separately; do not copy private payloads into an investigation artifact.

## Acceptance

Required evidence: quota unit/race tests, independent-client DynamoDB emulator tests,
WAF/origin policy tests, all affected frontend typechecks/lints/builds, onboarding unit
and shared runtime suites, CI/privacy/purge isolation guards, exact-commit CI, dev
WAF/origin/429 acceptance and production workflow/runtime checks. Record log-deletion
results and residual inventory only after the separately approved purge.
