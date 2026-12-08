# Shared development cutover

The owner requested moving Mark8ly to the new shared VPC/RDS, preserving the
existing URLs and users, re-enabling `Deploy (AWS)`, and removing the old
Mark8ly infrastructure only after the replacement is working. This is the
named authorization for the dev data cutover and conditional old Mark8ly
retirement. Production, credential rotation and deletion of unrelated resources
remain outside scope.

| Resource | Retained source | Shared target |
|---|---|---|
| AWS account / region | `737498657979` / `ap-south-1` | Same dev account and region |
| VPC | `vpc-00fc458c02b82ce74` | `vpc-0bdd0f13b1cb22fdd` |
| RDS identifier | `development-dbinstance` | `development-shared-postgres` |
| Immutable RDS ID | `db-INTIDZYQMZQ65HSYHGPVRMOYII` | `db-3JVMXNZ43HN2PRVLUOVJWQSAQU` |
| Product database | `mark8ly_marketplace_api` | Same logical database name |

The new shared RDS already hosts Roamie. Never restore a whole-instance snapshot
over it or change Roamie roles/databases. The existing seed is point-in-time;
replay the latest Mark8ly data after a bounded dev write freeze. Preserve the
marketplace role password, encrypted field keys, Cognito pools/clients, S3
objects, tenant identifiers, session keys and provider/webhook relationships.
Do not run cloned outbox workers before the old writers/workers are stopped.

1. Verify physical identities and capture source configuration and encrypted
   recoverable data before any destructive operation. Store protected evidence
   below `~/.local/state/tesserix-parallel-dev/2026-12-08/mark8ly-cutover/`.
2. Bound application connection pools and dev Lambda concurrency; the shared
   foundation allocates Mark8ly 20 connections on a server allowing 79 total.
3. Test the existing app image in the new private network against the seed,
   with background workers disabled and no public traffic. Test health,
   database readiness, migrations/version compatibility and product isolation.
4. Capture a fresh source snapshot/dump, freeze old dev writes and workers,
   copy only the Mark8ly logical database, restore grants and reconcile table
   counts and migration versions. Preserve divergent writes rather than
   silently reverting to the seed snapshot.
5. Switch the owning SST development stack to the new metadata/client group
   and refresh only DSN hostnames. Keep current public domains and identities.
   Verify all HTTP apps, API readiness, sign-in, storage and the single worker.
6. Re-enable the source-checked AWS dev workflow and verify a normal run against
   the new network/database. Capture the exact deployed revision and artifacts.
7. Retire only reviewed old Mark8ly resources after acceptance, keeping an
   encrypted final snapshot and the KMS key used by the shared target.

The old VPC also contains `helivanta-development` RDS, immutable ID
`db-WCLJA66UK636ITMBQ23MAFBO5M`. Network deletion must wait for that dependency
to be migrated and separately verified. Do not delete the old network while
either product still depends on it. The shared RDS storage key
`d5896e6c-7fa7-4b2f-98b9-623987559fc9` remains required by the new instance.

## Workflow disable audit

`deploy-aws.yml` (workflow ID `443465427`) was disabled by the migration agent
through the configured GitHub account `Sam123ben` to protect the retained dev
environment during the shared database ownership/network work. GitHub reports
`disabled_manually`. The org audit endpoint returned 404, so no independent
audit event or exact disable timestamp was recovered. `updated_at` on the
workflow object is not treated as an audit event. The owner has now requested
re-enabling it after the shared environment works.

## Verified shared cutover

The final copy reconciled 147 tables / 3,830 rows, table-content digests and
sequence state. The old application login is fenced and the runtime DSN changed
hostname only. The source encrypted snapshot is
`development-mark8ly-final-20261208-091721`.

Both APIs now use the shared VPC/RDS at 256 MiB and reserved concurrency 2;
each of their two database pools is capped at 2. The single private Backend task
uses 0.25 vCPU / 0.5 GiB. Signed API liveness/readiness and unauthorized-session
checks passed, as did public health URLs and existing CDN media. The storefronts
`awsdevtest`, `dimek`, `sugarcoat` and `the-bondi-store` returned 200; their admin
hosts redirect to dev login forms that return 200 with Google sign-in.
The owner explicitly waived the registered-seller sign-in check and requested
retiring both old Mark8ly and Helivanta AWS development resources.

SST can remove ECR tags when replacing independent image build resources.
All development maintenance tasks therefore reuse the Backend's immutable image
rather than building separate copies; the image resource retains its digest
on replacement/deletion. The workflow checks ECR availability before starting
migrations. Keep this invariant for local and hosted development deploys.
