# mark8ly on AWS

`sst.config.ts` deploys mark8ly into one account per stage (ap-south-1), on the stage's base domain (`<base>`: `dev.mark8ly.com` for development; its Route 53 zone lives in aws-foundation). The VPC and NAT
come from `aws-foundation`. Secrets rules are in `/AGENTS.md`.

| Piece | Runs as |
|---|---|
| marketplace-api admin and storefront (the former platform-api is served by the same binary under `/platform`) | Lambda (Go binary behind the Lambda Web Adapter), `RUN_WORKERS=false`, IAM-only function URLs |
| Background loops, crons, both outbox drainers, OpenFGA | One Fargate task, `Backend` (two containers) |
| Migrations | One-off Fargate tasks: `MarketplaceMigrate`, `PlatformMigrate`, `OpenfgaMigrate` |
| Onboarding (`<base>`) and storefront (`*.<base>`) | SST `Nextjs` (OpenNext on Lambda + CloudFront). Servers sign calls to the API function URLs with their own role and read secrets through `SSM_ENV` (`packages/aws-runtime`) |
| Media | S3 `Media` (served at `cdn.<base>`) and `MediaPrivate` (presigned URLs only), `MARKETPLACE_MEDIA_STORE=s3` |
| Postgres | RDS t4g.micro, Postgres 17. Databases `mark8ly_marketplace_api` (platform tables in its `platform` schema) and `openfga` |

Service-to-service calls go to the `Backend` task over Cloud Map (`*.mark8ly.internal`), not through
the function URLs.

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
2. **Databases and roles.** Connect to RDS through the NAT instance, which has SSM:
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

   `db/marketplace-migrator-url` is written by SST.
4. **Migrate.** Run `OpenfgaMigrate`, `MarketplaceMigrate` and `PlatformMigrate` (`aws ecs run-task`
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

## Calling the APIs

The function URLs are IAM-only until the CloudFront/auth front door exists:

```sh
curl --aws-sigv4 "aws:amz:ap-south-1:lambda" --user "$AWS_ACCESS_KEY_ID:$AWS_SECRET_ACCESS_KEY" \
  -H "x-amz-security-token: $AWS_SESSION_TOKEN" "<marketplaceAdmin URL>/health"
```

## Not here yet

Admin app and sign-in (Phase 2), EventBridge crons (they still run in-process in Backend), Pub/Sub→SNS/SQS, the carrier-secret store (`SHIPPING_SECRET_STORE=inline`), Zitadel (off), alarms.
