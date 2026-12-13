# Shared account security policy and cost decision

Development delivery also validates the final Lambda environment byte size before
AWS applies it. Non-secret managed-shipping metadata is stored in the free Standard
SSM parameter `/mark8ly/development/shipping/connections`, read through the existing
Lambda extension and ECS bindings with exact-path permissions. Carrier credentials
remain separate encrypted SecureStrings. The parameter uses neither the Advanced
tier nor higher API throughput.

The owner selected the free baseline on 2026-12-13 and explicitly approved disabling
the newly created development GuardDuty detector. The shared definition lives in
[aws-foundation PR 20](https://github.com/tesserix/aws-foundation/pull/20), under
`modules/free-account-security`:

- Enable all four account-wide S3 public-access protections.
- Enable the standard ACCOUNT external IAM Access Analyzer.
- Do not provision paid GuardDuty, Security Hub, email, Lambda or DynamoDB resources
  in new production/platform security roots.
- Retain already-created development monitoring resources disabled; do not delete
  them or findings to hide alerts. Both EventBridge email rules and the notifier's
  runtime flag are disabled, including queued-event publication.

All three configured foundation member-account roots use this definition:
development 737498657979, production 838547582458 and platform 916521377677. The
separate organization management account is not implicitly an application target.
Source consistency is not proof of deployment: development is applied and verified;
production/platform still require an authorized write identity and target verification.

The development detector reports DISABLED, the two finding-email rules DISABLED,
and runtime notifications false. Account S3 blocking remains enabled and the external
analyzer ACTIVE. The final development state consolidation/SNS completion succeeded;
a subsequent Terraform plan reported no changes. No paid deduplication table or
scheduled digest was deployed. The S3/analyzer resources were moved only within
Terraform's logical state addresses, preserving physical IDs.

The first analyzer scan produced permission findings, not proof of intrusion.
For example, finding bb7a9e8c-6ba1-4358-8ca6-1ba39c0157ea describes the existing
OrganizationAccountAccessRole trust to management 329930151578 and isPublic=false.
Public Lambda endpoint findings still require origin/authentication review. No
finding was archived or automatically declared safe to suppress emails.

## Mark8ly verification

```sh
node infra/aws/scripts/security-posture.mjs development tesserix-development
node infra/aws/scripts/security-posture.mjs production tesserix-production
```

This checker is read-only. It verifies the AWS account first, pins Mumbai, bounds
CLI calls and prints status/resource metadata. It never fetches decrypted parameters
or payloads; its only SSM value read is the named non-secret origin-enforcement marker.
The `guardduty-no-paid-analysis` check passes for absent or disabled detectors and
fails for an enabled detector, matching the owner's cost policy. That check is a
cost-policy check, not evidence of threat-detection coverage.

The other checks inspect the shared free controls and selected application storage,
database, edge/WAF/transport, origin marker and CloudTrail controls. FAIL means a
measured gap, UNKNOWN means the inspection could not establish the control. Either
exits 1; identity/usage failure exits 2. Missing inventories cannot silently pass.
An absent bucket policy is not a public policy grant; ACL/public-block controls are
assessed separately. Default CloudFront certificate minimums and marker checks do
not prove every deployed origin/tenant authorization path is protected.

Seller Cognito IAM is also narrowed to AdminCreateUser, AdminGetUser,
AdminSetUserPassword and AdminDeleteUser on the seller pool. LinkUser retains its
existing ForgotPassword permission. Existing WAF description and viewer-identity
security fixes are preserved. No credential is copied or rotated by this change.

Existing application SSM credential-write permissions are still a separate issue:
isolate and verify the credential-writing flows before removing runtime mutation
grants. This baseline does not claim a complete application security assessment,
operator/root MFA verification or coverage of every region and legacy GKE resource.

## Validation and delivery limits

Executed in the isolated Mark8ly security checkout:

- `node --test infra/aws/scripts/*.test.mjs`: 60 passed.
- `python3 .github/scripts/test-origin-guard-rollout.py`: 4 passed.
- Node syntax checks and shared ESLint rules for changed JavaScript: passed.
- Credential scan, diff whitespace and document link checks: passed.

The foundation change passed its 9 mocked Terraform safety cases, 7 Node cases,
all three root validations, formatting and credential scan. Its live development
apply and no-drift verification are distinct from mocked test evidence.

Foundation Actions initially could not start due its private-repository billing
restriction. The owner authorized a temporary public CI run followed by restoring
privacy; no spending limit was increased. Mark8ly is already public and has its own
CI results. No SST build or Mark8ly application rollout is claimed here; source
publication, hosted check results and live rollout must be reported separately.
Disabling new monitoring prevents its future analysis/execution charges. It does
not erase prior usage or guarantee an unchanged total AWS bill from other workloads.
