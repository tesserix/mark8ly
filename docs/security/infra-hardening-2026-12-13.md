# Infrastructure security inspection and prepared hardening

Inspected 2026-12-13 using authenticated AWS metadata APIs. No live infrastructure
was modified, no credentials were read or rotated, and no active exploitation,
intrusive scan, commit, push or deployment was performed. These findings are
point-in-time observations, not a claim that the applications are unhackable.

## Scope and trust boundaries

Protect customer/tenant records, private artwork, application credentials and
deployment authority from anonymous internet clients, foreign tenants, compromised
dependencies and compromised workload identities. Verify identity and authorization
at the edge, application/object, storage and control-plane boundaries. This pass
inspects AWS controls and narrows one IAM grant; it is not a complete tenant access,
SSRF, upload, dependency or application penetration assessment.

| Target | Verified account | Inspected identity | Region |
| --- | --- | --- | --- |
| Development | 737498657979 | IAM Identity Center assumed Admin role | ap-south-1 |
| Production | 838547582458 | IAM Identity Center assumed ReadOnly role | ap-south-1 |

CloudFront and its WAF are global; edge ACLs are in us-east-1. No GCP/Kubernetes
mutation was attempted. Historical GKE resources, other AWS regions, Cloudflare
account settings and third-party SaaS access remain unverified.

## Observed controls

- The shared stage databases are private and encrypted, have deletion protection,
  and retain automated backups for seven days (development) or fourteen (production).
  Their security groups accept PostgreSQL from named groups, not public CIDRs.
  This is backup configuration evidence, not a successful restore exercise.
- The Mark8ly application security groups accept internal port 8087 only from
  their own group; no public ingress was observed on those groups.
- Named Mark8ly CloudFront distributions have the application edge WAF attached,
  HTTPS viewer policies and TLS 1.2 minimum certificate policies. The unnamed
  custom-domain distributions also reference the stage WAF. AWS default
  CloudFront certificates report a separate minimum-policy behavior: the checker
  does not assert TLS 1.2 enforcement on default CloudFront hostnames.
- Both stage origin-enforcement SSM markers are `true`. This verifies the marker,
  not an end-to-end attempt to bypass each Lambda origin. Static/image optimizer
  exclusions documented in [API enforcement](api-enforcement-2026-12-13.md) remain.
- Organization CloudTrail is multi-region, validates log files and reports active
  logging with recent delivery in both accounts. Status was queried using the
  organization trail ARN, since the short name belongs to the management account.
- The main media, private media and frontend asset buckets have all four
  bucket-level public-access blocks enabled; policy status reports not public.

## Findings and disposition

| Priority | Finding | Evidence and action |
| --- | --- | --- |
| High | No GuardDuty detector in either Mumbai account | `list-detectors` returned empty. Prepared enabled detectors in aws-foundation; not applied. Detection is regional and notification routing still needs an owner/destination. |
| High | No account-wide S3 public-access block in either account | Both APIs returned `NoSuchPublicAccessBlockConfiguration`. Prepared all four controls in aws-foundation; review every product's bucket usage before applying. Existing application bucket blocks already provide protection. |
| High | Application IAM can mutate credential parameters | Existing `domainPermissions` grants SSM PutParameter/DeleteParameter on the stage `app-secrets/*` subtree to runtime consumers. This conflicts with AGENTS.md. Move writes to an isolated provisioning identity, verify every writer/reader, then remove runtime writes; blindly deleting grants would break existing credential flows. Not changed in this pass. |
| Medium | No active ACCOUNT external Access Analyzer in Mumbai | Both inventories returned empty. Prepared account analyzers in aws-foundation; findings must be reviewed and acted on. |
| Medium | Older production redirect bucket lacks a bucket-level public-access block | `mark8ly-production-onboardingcdnredirectbucketbucket-kekctrst`. Its policy is absent, which is not evidence of a public grant. The proposed account block covers this bucket; bucket-level protection remains a defense-in-depth follow-up in the owning application stack. Do not delete the bucket as remediation without named approval. |
| Medium | Seller identity policy grants every Cognito Admin operation | Replaced runtime and LinkUser wildcard grants with AdminCreateUser, AdminGetUser, AdminSetUserPassword and AdminDeleteUser, scoped to the seller pool. Existing ForgotPassword permission on LinkUser is preserved. Local implementation tested; not deployed. |
| Verify | Account summaries report root MFA disabled | Both have AccountMFAEnabled=0 and AccountAccessKeysPresent=0. Confirm with the organization owner whether root credentials have been centrally removed. If a root sign-in credential remains, require root MFA through the approved root-access process. Do not infer exposed root access or reset credentials from this summary alone. |
| Verify | Security Hub CSPM is not subscribed in either Mumbai account | Consider a separate foundation-owned rollout with prerequisite AWS Config coverage, alert ownership and cost review. Not provisioned here. |
| Verify | Operator MFA, emergency access, CI trust and tenant isolation | Identity Center role use alone does not prove MFA enforcement. Verify identity-provider conditional access, session policy, GitHub environment/reviewer protection, OIDC subject restrictions, branch controls, stale credentials and per-object authorization. |

The development account also contains an unrelated media load-balancer security
group permitting all IPv4 ingress. Attachment and application ownership were not
established. It is not evidence that Mark8ly is exposed through it; investigate in
the owning product before changing the shared account.

## Changes prepared

Mark8ly owns the narrowed Cognito policy and a repeatable, read-only checker:

```sh
node infra/aws/scripts/security-posture.mjs development tesserix-development
node infra/aws/scripts/security-posture.mjs production tesserix-production
```

The checker verifies the account before resource inspection, pins Mumbai, bounds
CLI calls, never fetches decrypted parameters, and reads only the named non-secret
origin marker. Reports contain control status and resource metadata, not payloads
or AWS diagnostic text. `FAIL` means a measured policy gap, `UNKNOWN` means inspection
could not establish the control. Either causes exit 1; identity/usage failure exits 2.
An absent bucket policy means no public policy grant, not a public bucket. ACL/block
checks are assessed independently. A missing inventory cannot silently pass.

The checker covers selected baseline controls, not every WAF rule/action, IAM grant,
origin response, network attachment or security service. Tests exercise account
mismatch, denied reads, missing safeguards/inventories, disabled controls, public
databases and safe diagnostics. The existing CI policy job already runs the AWS
script test glob; no cloud credentials or additional CI write permissions were added.
It is a manually invoked inspection, not a deployed continuous monitoring system.

Live reports: [development](infra-posture-development-2026-12-13.json) has 23 of 26
controls passing; [production](infra-posture-production-2026-12-13.json) has 24 of 28
passing. Counts are checklist observations, not a security score or proof of safety.

The sibling aws-foundation checkout contains `modules/account-security` and
`security/{development,production}`. Its security README records exact accounts,
resources, state/plan prerequisites, shared-account impact and outstanding rollout
acceptance. No new state was written to an AWS backend. Account controls are not
silently embedded in the application SST stack.

## Validation and remaining delivery gates

Executed:

- `node --test infra/aws/scripts/*.test.mjs`: 64 passed, including the new tests.
  Cognito and posture regressions were first run failing, then passing.
- `python3 .github/scripts/test-origin-guard-rollout.py`: 3 passed.
- `node --check infra/aws/scripts/security-posture.mjs`: passed.
- ESLint on the four changed/new JavaScript files using `packages/eslint-config/base.js`
  through a temporary default-export wrapper, Node globals and `--max-warnings 0`:
  passed. A plain root ESLint invocation first failed because no root flat config
  exists; directly passing the named-export base config produced an empty config,
  so neither attempt was treated as lint acceptance.
- `git diff --check`: passed in both repositories.
- Foundation `terraform init -backend=false`, `terraform validate` for the module
  and both stage roots, `terraform test` for the module, and scoped recursive
  `terraform fmt -check`: passed. The test uses a mocked AWS provider and made no
  cloud changes. See the foundation security README for exact commands.
- SST typecheck command:
  `./node_modules/.bin/tsc --noEmit --skipLibCheck --module ESNext --moduleResolution bundler --target ES2022 --allowJs infra/aws/sst.config.ts`.
  Failed with 24 errors, including generated SST/Pulumi types, missing Cloudflare
  globals and the existing image transform return type. Comparing the existing
  checkout with only this pass's SST changes reversed produced the same 24
  diagnostics, byte-for-byte after temporary filename normalization. This is a
  pre-existing validation blocker, not a passing typecheck.

No application build, exact-commit CI, real Terraform backend plan, cost acceptance,
notification delivery, development rollout or production rollout is claimed. The
working tree contains substantial unrelated shipping work; a whole-stack deploy
would include those edits. Separate the security release without discarding them,
resolve the relevant validation gate and follow the owning delivery process.

Before production rollout, obtain approval for the named account controls and
seller IAM change under AGENTS.md's explicit production-rollout rule. No credential
rotation, migration, rollback or resource deletion is part of this proposal. Finish
monitored alert routing and acceptance before marking detection operational; the
owner has been asked for the monitored email address.
