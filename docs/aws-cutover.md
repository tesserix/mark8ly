# mark8ly prod cutover: GKE → AWS

Moves live traffic for `mark8ly.com` from GKE to the AWS prod stack (#1231). Rehearsed 2026-12-10
(#1230): the copy takes about 9 minutes, almost all of it the restore through the SSM tunnel.
Plan a 30-minute maintenance window at low traffic.

Scripts are in `infra/aws/scripts/cutover/`. They read prod (GKE and AWS), so a person runs them
with `aws login --profile tesserix-mgmt` and the prod GKE kubectl context.

## Before the day

- [ ] Day-1 platform tickets work from AWS admin (#1228).
- [ ] Owners told: on <date> they get a password reset email from Mark8ly; stores and data unchanged.
- [ ] AWS prod reset to empty: `reset-db.sh` (stop the Backend first). Then delete the smoke-test
      Cognito users in both pools (Sellers, Shoppers), or LinkUser can collide with them.
- [ ] Latest `main` promoted to prod and healthy (alarms OK in Slack).
- [ ] Media pre-copied, so the window only syncs what changed:
      `bash infra/aws/scripts/copy-media.sh production mark8ly-production-mediabucket-ncsusvhu mark8ly-production-mediaprivatebucket-bczoekww`

## Window

| Step | Command | Expect |
|---|---|---|
| 1. Freeze GKE writes | `bash freeze-gke.sh on` | `read-only: on`. GKE still serves reads |
| 2. Copy the database | `ALLOW_REPLACE=1 bash copy-db.sh` | all tables and sequences `match`; migrations, seed, authz-import done; media URLs rewritten |
| 3. Sync media | `copy-media.sh` as above | GCS and S3 object counts equal |
| 4. Start the Backend | `aws ecs update-service --cluster mark8ly-production-ClusterCluster-bceombeb --service Backend --desired-count 1` | service stable, alarms OK |
| 5. Check on AWS via hosts override | an existing store's storefront and admin, a product image | 200, images load |
| 6. DNS (Cloudflare, mark8ly.com) | apex and `www` → `d28pwmd29xh4rt.cloudfront.net`; `*` → `d3crw986xite33.cloudfront.net`; `cdn` → `d34dipiulq6mjm.cloudfront.net`. All **DNS only** (grey cloud); remove the tunnel routes for these names | `curl -sI https://mark8ly.com` shows `x-amz-cf-id` |
| 7. Link sellers | `bash link-users.sh` (dry run, check the list), then `SEND=1 bash link-users.sh` | every user `exit 0`; each gets a reset email |
| 8. Webhooks | Stripe billing endpoint and Resend webhook URLs unchanged (`admin.mark8ly.com/...`); send a Stripe dashboard test event | 200 in the Stripe dashboard |

## Rollback

Until step 7, nothing outside our systems has changed:
1. Cloudflare records back to the GKE tunnel (`PROD_MARKETLY`).
2. `bash freeze-gke.sh off`.
3. Stop the AWS Backend (`--desired-count 0`).

After step 7, sellers have AWS passwords. Rolling back still works (GKE keeps its own logins), but tell them.

## After

- Soak a few days with alarms in Slack; GKE stays up, frozen, as the fallback.
- Then remove mark8ly from GKE (#1237).
