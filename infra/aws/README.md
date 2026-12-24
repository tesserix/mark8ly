# mark8ly on AWS

`sst.config.ts` deploys mark8ly into one account per stage (ap-south-1), on the stage's base domain (`<base>`: `dev.mark8ly.com` for development; its Route 53 zone lives in aws-foundation). The VPC and NAT
come from `aws-foundation`. Secrets rules are in `/AGENTS.md`.

| Piece | Runs as |
|---|---|
| marketplace-api admin and storefront (the former platform-api is served by the same binary under `/platform`) | Lambda (Go binary behind the Lambda Web Adapter), `RUN_WORKERS=false`, IAM-only function URLs |
| Background loops, crons, both outbox drainers (and OpenFGA until `rollout = 3`) | One Fargate task, `Backend` |
| Migrations and one-off jobs | Fargate tasks: `MarketplaceMigrate`, `PlatformMigrate`, `PlatformSeed` (reference data), `LinkUser`; until `rollout = 3` also `OpenfgaMigrate` and `AuthzImport` |
| Onboarding (`<base>`), storefront (`*.<base>`) and admin (`admin.<base>`, `{slug}-admin.<base>`) | SST `Nextjs` (OpenNext on Lambda + CloudFront). Storefront and admin share the `Web` Router, which owns `*.<base>` (see below). Servers sign calls to the API function URLs with their own role and read secrets through `SSM_ENV` (`packages/aws-runtime`) |
| Sign-in | Cognito pools `Sellers` and `Shoppers` (username = email, `USER_PASSWORD_AUTH`, app clients without a secret). `IDENTITY_PROVIDER=cognito`, `AUTH_ROUTES_ENABLED=true`, roles in Postgres (`AUTHZ_BACKEND=postgres`) |
| Mail | Development API/worker and Cognito custom email senders use Resend from `noreply@mark8ly.com`, restricted to `DEV_RECIPIENTS`. One shared Secrets Manager ARN comes from `/platform/development/messaging/resend-api-key-arn`; no credential value is in SST state or Lambda environment variables. SES identity/event resources remain configured separately; SES sandbox approval is not required for Resend delivery. |
| Media | S3 `Media` (served at `cdn.<base>`) and `MediaPrivate` (presigned URLs only), `MARKETPLACE_MEDIA_STORE=s3` |
| Postgres | RDS Postgres 17. Databases `mark8ly_marketplace_api` (platform tables in its `platform` schema) and `openfga` |

Service-to-service calls go to the `Backend` task over Cloud Map (`*.mark8ly.internal`), not through
the function URLs.

## Production capacity

CloudFront serves cache hits. The Next.js servers and Go APIs use on-demand Lambda
concurrency, so active executions grow with requests and fall to zero when idle.
For a 20-user check, exercise a representative storefront and admin mix in an isolated
environment. Compare end-to-end p95 latency, API 5xx responses, Lambda throttles and
database connections during the ramp, steady load and cooldown. One user can issue
several requests at once.

Keep the ARM Backend at one desired task (0.25 vCPU, 512 MiB). ECS rolling deployments
can briefly overlap tasks. Check CPU, memory and job delays before increasing task
size. Separate scheduled sweeps or coordinate their execution before adding replicas.

The foundation Terraform root `shared/prod` owns the shared single-AZ
`db.t4g.small`. Its gp3 storage grows from 20 to 100 GiB and cannot shrink in place.
Compute is fixed. Review the Mark8ly budget of 20 connections against actual pool
usage before increasing concurrency. RDS connection metrics cover all tenants of
the instance.

## Commands

SST cannot follow the `aws login` profile chain, so export credentials first:

```sh
cd infra/aws && npm ci
eval "$(aws configure export-credentials --profile tesserix-development --format env)"
npx sst diff --stage development
npx sst deploy --stage development
```

The config refuses any other account than the one mapped to the stage.

## First bring-up of a stage

1. `sst deploy`. Until steps 2 to 4 are done, the Backend task restarts in a loop because its
   parameters don't exist yet. That's expected.
2. **Databases and roles.** Production (and any fresh stage on a foundation-owned instance):
   `AWS_PROFILE=tesserix-prod bash scripts/bootstrap-db.sh production`, before the first deploy.
   It creates `mark8ly_marketplace_api`, the `marketplace_app` login with development's grants,
   and stores `marketplace-api/database-url`; safe to re-run. Otherwise by hand: connect to RDS
   through the NAT instance, which has SSM:
   `aws ssm start-session --target <nat-instance-id> --document-name AWS-StartPortForwardingSessionToRemoteHost --parameters host=<dbHost>,portNumber=5432,localPortNumber=15432`.
   The master password is in the Secrets Manager secret that SST created for `Db`. Create the
   `openfga` database. Then create one login role per consumer (`marketplace_app` with access
   to the `public` and `platform` schemas, and `openfga` owning its database).
   The master user is the migration user, and no app reads its credentials.
3. **Parameters** (SecureString, under `/mark8ly/<stage>/`). Pipe each value in on stdin so it
   never lands on a command line:

   ```sh
   openssl rand -base64 32 | tr -d '\n' | aws ssm put-parameter --type SecureString \
     --name /mark8ly/development/internal-auth-secret --value file:///dev/stdin
   ```

   | Name | Value |
   |---|---|
   | `marketplace-api/database-url`, `openfga/datastore-uri` | `postgres://<role>:<password>@<dbHost>:5432/<db>?sslmode=require` |
   | `internal-auth-secret`, `platform-internal-auth-secret`, `audit-ingest-secret`, `storefront-key`, `marketplace-api/customer-session-secret` | random |
   | `marketplace-api/encryption-key` | 32 random bytes, base64. **With a copy of prod data this must be prod's key**, or encrypted columns can't be read |
   | `auth/session-encrypt-key` | **Exactly 32 characters**, used as raw AES-256 key bytes (not base64-decoded; 16 or 24 also work, a 44-character base64 of 32 bytes does not): `openssl rand -base64 24 \| tr -d '\n'` |
   | `auth/email-otp-pepper` | random, at least 16 bytes: `openssl rand -base64 32 \| tr -d '\n'` |

   `db/marketplace-migrator-url` is written by SST.
4. **Migrate.** Run `OpenfgaMigrate`, `MarketplaceMigrate`, `PlatformMigrate` and `PlatformSeed` (`aws ecs run-task`
   with the task definitions SST created, in the private subnets with the `App` security group).
   Then load the OpenFGA model and the `mark8ly-platform` store, or restore them with the data copy.
   The Backend task settles once OpenFGA has its store. If its deployment already gave up while
   parameters were missing, `aws ecs update-service --force-new-deployment` restarts it.

   **Restoring a prod copy** (development did this on 2026-12-05): `pg_dump --no-owner --no-privileges`
   each GKE database. Restore marketplace as the master user. Restore platform into a scratch
   database, rename its `public` schema to `platform`, dump that schema and restore it into
   `mark8ly_marketplace_api`. Restore openfga as the `openfga` role, after the master user creates
   `pg_stat_statements` in it and the dump's `CREATE EXTENSION` line is removed (only
   `rds_superuser` can create it). Then re-run the `marketplace_app` grants and compare row counts
   per table. The migration tasks should then find nothing to apply.
   Then, on any stage other than production, run `scripts/dev-safety.sql` (switches off live payment
   configs and merchant webhooks), `scripts/copy-media.sh` (reads prod GCS) and
   `scripts/rewrite-media-urls.sql -v to=https://cdn.<base>`.

## Phase 2 rollout (sign-in, admin, no OpenFGA)

`rollout` at the top of `run()` in `sst.config.ts` stages the change on a stage that still has
OpenFGA. Deploy once per step, bumping the number in between:

1. **Before deploying:** create `auth/session-encrypt-key` and `auth/email-otp-pepper` (table
   above); the API Lambdas and Backend fail to boot without them. Optionally list your test
   addresses in `dev-recipients.json` (gitignored; copy `dev-recipients.example.json`), never in git.
2. **`rollout = 1`, deploy.** Creates the Cognito pools, the SES identity and the `AuthzImport`
   task, and switches the APIs to Cognito, Postgres roles and SES. The storefront gives up
   `*.<base>`, because CloudFront refuses an alias that another distribution still holds; its
   hostnames are down until `rollout = 2`. Each recipient gets an SES confirmation link to click.
3. **Right after that deploy**, run `MarketplaceMigrate` (migrations 154 to 156; the new API code
   refuses to start until they ran) and then `AuthzImport` (copies the OpenFGA role tuples into
   `tenant_members`/`store_members`; idempotent, safe to rerun). Until both have run, the API
   is down or answers without roles. Check AuthzImport's log: it must find `platform.stores`
   (its `DATABASE_URL` has no `search_path=platform`); a "relation does not exist" error means
   the import did not run.

   Then make sure the Backend runs the **newest** task definition. Rollout 1 turns off the ECS
   circuit-breaker rollback, but if an earlier attempt rolled back, ECS stays on the old revision
   (which now fails the schema check too), and neither `--force-new-deployment` nor a re-run of
   `sst deploy` (no diff) moves it:

   ```sh
   C=mark8ly-development-ClusterCluster-hetksbrd
   aws ecs describe-services --cluster $C --services Backend --query 'services[0].taskDefinition' --output text
   aws ecs list-task-definitions --family-prefix $C-Backend --sort DESC --max-items 1 --query 'taskDefinitionArns[0]' --output text
   # if the two differ:
   aws ecs update-service --cluster $C --service Backend --task-definition <newest ARN from above>
   ```

   **Checks before going further:**
   - Cognito sends its codes through the SES identity (DEVELOPER mode). If sign-up or reset codes
     never arrive and Cognito reports an SES authorization error, add an
     `aws.sesv2.EmailIdentityPolicy` on the `Mail` identity allowing `cognito-idp.amazonaws.com`
     `ses:SendEmail`/`ses:SendRawEmail`.
   - In the SES sandbox the new-device email OTP and Cognito codes only reach verified
     addresses: the test account you sign in with (the-bondi-store's) must be in
     `dev-recipients.json`, with its confirmation link clicked, or sign-in stops at the OTP step.
4. **`rollout = 2`, deploy.** The `Web` Router takes `*.<base>` and serves the storefront and the
   admin app. Sign in at `https://admin.<base>`.
5. **`rollout = 3`, deploy**, once sign-in and roles are checked. Removes the OpenFGA container,
   `OpenfgaMigrate` and `AuthzImport`. The `openfga` database and its parameter stay until retired
   by hand.

**Linking existing users.** Users from before Cognito (Zitadel ids) have no sign-in until
`LinkUser` runs for them, once per person, after `AuthzImport`:
`link-user --email <login email> --user-id <their mark8ly user id>`. It creates the sellers-pool
account with a random permanent password nobody sees, maps it to the old id in
`auth_identities`, moves role rows keyed by the user's email (the login email, plus the owner
or accepted-invitation email the platform tables hold for that id) to the id, and has Cognito
email a password reset code. In the SES sandbox the address must be a verified recipient first.
Rerunning is safe and sends a new code; an email already linked to another user fails.
Run it with the container command overridden, e.g.
`aws ecs run-task ... --overrides '{"containerOverrides":[{"name":"LinkUser","command":["/usr/local/bin/link-user","--email","<e>","--user-id","<id>"]}]}'`
(check the container name with `describe-task-definition`).

New store slugs ending in `admin` are refused at sign-up (they would land on the admin app,
below); existing ones are unaffected.

**Admin host routing.** CloudFront lets only one distribution hold the `*.<base>` alias, and
admin hosts sit under it, so storefront and admin share one Router. The Router turns each
route's host pattern into a regex (`*` becomes `.*`) and the longest matching pattern wins:
admin's `*admin.<base>` beats the storefront's `*.<base>`. The catch: a store slug ending in
`admin` without a hyphen (`sysadmin.<base>`) also lands on the admin app.

## Calling the APIs

The function URLs are IAM-only until the CloudFront/auth front door exists:

```sh
curl --aws-sigv4 "aws:amz:ap-south-1:lambda" --user "$AWS_ACCESS_KEY_ID:$AWS_SECRET_ACCESS_KEY" \
  -H "x-amz-security-token: $AWS_SESSION_TOKEN" "<marketplaceAdmin URL>/health"
```

## Store credentials from OpenBao

AWS reads tenant payment, carrier, tax and custom-domain keys only as AES ciphertext in the row
(`SHIPPING_SECRET_STORE=inline`, key `marketplace-api/encryption-key`, which must be prod's).
Rows copied from GKE still hold `bao://` paths, so those stores show no payment method or live
rates on AWS. `carrier-secrets-backfill -to=inline` rewrites them. It runs **on GKE** (it reads
OpenBao under the marketplace-api ServiceAccount) against the GKE database, then the next data
copy carries the rows to AWS. Run it as a Job from the current marketplace-api image, with that
deployment's env (`DATABASE_URL`, `ENCRYPTION_MODE=aes`, `ENCRYPTION_KEY`, `SHIPPING_SECRET_STORE=bao`,
`OPENBAO_*`):

```sh
carrier-secrets-backfill -to=inline                  # dry run: lists every bao:// row it would move
carrier-secrets-backfill -to=inline -dry-run=false   # writes; verifies each read-back first
carrier-secrets-backfill -verify                     # every reference resolves (exit 1 if not)
```

GKE keeps working afterwards (its chain store reads inline refs), but its admin engine lazily
rewraps rows it reads back to `bao://`. So: run it once before a rehearsal copy, and again at
cutover after GKE stops taking writes, immediately before the final data sync. It never deletes
OpenBao entries; retire those only after AWS has served every store.

## Not here yet

Leaving the SES sandbox, Pub/Sub→SNS/SQS (merchant push), custom-domain certificates (CloudFront/ACM), the personalisation upload sweep (GCS-only), Zitadel (off), alarms. Crons run in-process in Backend (`IN_PROCESS_SWEEPS`), so keep it at one task.

## Shared development Postgres transition

The prepared development source references the existing foundation contract at
`/platform/postgres/{resource-id,security-group-id}` instead of creating a
product RDS. Production's existing ownership is unchanged. The existing lookup
secret tag remains on RDS so the same migration credential is read; app
credential parameter paths and database names stay product-specific.

This source change must not be blindly deployed over the old managed SST state:
first capture state, publish/verify metadata, freeze automated dev deployment,
and use the reviewed SST state-only release for the database's managed children
and database security group. SST `state remove` does not delete physical objects,
but a name of `Db` matches both the component and group; release children first
and retain/recreate the component as the read-only reference. Verify the next
SST preview has no physical database deletion/replacement before deployment.
The new `Shared Postgres reference preview` workflow only previews and keeps raw
state/recipient inputs out of logs. Shared-resource adoption belongs to the
`aws-foundation/shared/development/postgres` stack, which verifies release of all
SST ownership before adoption. Recheck that proof immediately before applying a
fresh saved foundation plan; never apply an old handoff plan after another deploy.

The shared instance and its secret, subnet/parameter groups and security group
must survive a development product teardown. Existing `openfga` storage is not
removed by this transition. Any role/data retirement or migration requires its
own reviewed plan and applicable approval.

The owner subsequently requested the neutral RDS identifier
`development-dbinstance`. Foundation resolves the same permanent resource ID
before/after rename; this source uses `/platform/postgres/resource-id` and needs
no hard-coded identifier change. The foundation [cutover plan](https://github.com/tesserix/aws-foundation/blob/feat/shared-development-postgres/shared/development/rename.md)
includes a retained encrypted snapshot, state-only handoff, in-place rename and
host-only updates to the three Mark8ly SecureString DSNs. Passwords, logical DBs
and secret lookup tags are retained. Supporting physical names are not renamed.

The deployment workflow validates the SST diff with the DB safety parser before
any deployment. Its `reference-only` dispatch mode skips schema tasks during
both ownership handoff and endpoint refresh. The runtime endpoint revision
refreshes marketplace Lambda processes and the backend ECS task after rename,
loading updated DSNs. Never deploy the old DB-owning source after release, or
re-enable auto-deploys before the reviewed reference source is authoritative.
The pre-release preview's `unsafe=true` is an intentional stop, not a
reference-only deployment or permission to bypass the guard.

At the 2026-12-08 pre-rename checkpoint, the encrypted snapshot
`development-dbinstance-before-rename-20261208` is available. Dev auto-deploys
are temporarily frozen. Supported SST state-only removal released exactly nine
records: instance, subnet/parameter groups, secret/version, password generator,
component-version metadata, component and DB security group. Every intermediate
state was captured privately and unrelated resource IDs/outputs were verified
unchanged. AWS confirms that the physical database remains available under its
old identifier with the same resource ID. A fresh safe preview and reference
deployment are still required; the ownership gate remains false until the
read-only external instance record exists. No RDS rename has occurred yet.

## Request monitoring and media quarantine

The CloudWatch dashboard `mark8ly-<stage>-calls` shows five-minute WAF, Lambda and
S3 counts. Dimensions identify infrastructure only. AWS request metrics are
best effort. Do not add request samples, URLs, object keys, identities or bodies.
SST log groups also mask selected sensitive fields on new events. Keep source
redaction enabled. Detection can miss personal data, historical events are
unchanged, and principals with `logs:Unmask` can retrieve originals.

### First rollout to a populated stage

**Development denies reads of untagged media.** Production requires its own
approved rollout and starts with tagging only. Coordinate the
two passes before merging into an auto-deployed branch. Pause concurrent deploys.
Standalone GuardDuty Malware Protection for S3 is metered separately from the
account detector. Budget for uploads, existing objects, S3 requests and tags,
retained noncurrent versions, extra origin reads, and CloudWatch data protection
and metrics. Versioned deletes leave older bytes in storage. Review retention
and erasure requirements before enabling versioning.

1. Verify account, region and stage. Inventory existing tags and notification
   settings on Media and MediaPrivate. Resolve conflicts before deployment.
   The scanner owns object tagging and maintains S3 EventBridge notifications.
2. Keep the production exception in `mediaPolicy` during the initial SST deploy. This protects tags and enables scans while **reads remain
   unrestricted by verdict**. Restrict public traffic during preparation.
   Check both plans are ACTIVE and versioning is effective. Use GuardDuty
   on-demand scans for existing versions that must remain readable. Reconcile
   inventory and verdicts, including uploads during provisioning. Never assign
   clean tags manually. Keep threats and unresolved files quarantined.
3. After approval, remove that exception, update its test and deploy the same stage. Invalidate existing
   media CDN entries and any downstream image caches before restoring traffic.
   Verify a clean synthetic upload becomes readable, and pending, skipped,
   infected and failed versions cannot be fetched by signed GET, HEAD or CDN.
   Check an overwrite, a versioned GET and a forged tagging attempt. Confirm
   that scan exceptions reach the alarm without keys or payloads. An absence
   of exceptions does not prove the scanner is active.
4. A newly denied read may be pending. The API and CSV worker retry briefly
   before returning an error. Check plan health, tagging and scan status before
   retrying. Keep enforcement active during scanner outages.

The gate applies to S3 media and CSV objects. Downloads check the version's
verdict at S3. Already downloaded copies, generated exports, direct carrier
responses and credential forms bypass S3. These need separate application
controls. Do not copy provider credentials into media storage for scanning.
