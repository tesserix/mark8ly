# Restoring the production database

Production runs one RDS for PostgreSQL instance, `prod-postgres` (owned by
aws-foundation, read by mark8ly through `/platform/postgres/*` in SSM).

| | |
|---|---|
| Backups | automated daily snapshots, **14 days** retention |
| Point-in-time restore | to any second in the last 14 days (latest restorable time trails by about 5 minutes) |
| Multi-AZ | **no**: an availability-zone outage means restoring, not failing over (#1323) |
| Copy outside the region | **none** (#1323) |

## When to restore

- Data was deleted or corrupted (a bad migration, a bug, a mistaken manual
  change): restore to a point just before it, into a **new** instance, and
  copy back what was lost. Never restore over the live instance.
- The instance is lost: restore the latest restorable time into a new
  instance and point the app at it.

## Restore into a new instance

```sh
AWS_PROFILE=tesserix-prod aws rds restore-db-instance-to-point-in-time \
  --region ap-south-1 \
  --source-db-instance-identifier prod-postgres \
  --target-db-instance-identifier prod-postgres-restored-YYYYMMDD \
  --restore-time 2026-12-15T01:00:00Z \
  --db-subnet-group-name prod-postgres \
  --vpc-security-group-ids <prod-postgres's security group> \
  --db-parameter-group-name prod-postgres17 \
  --no-publicly-accessible
# or --use-latest-restorable-time instead of --restore-time
aws rds wait db-instance-available --db-instance-identifier prod-postgres-restored-YYYYMMDD
```

The new instance has the master password the old one had at the restore
point. Reach it the way `infra/aws/scripts/bootstrap-db.sh` does: an SSM
port-forward through the NAT instance, credentials from the admin secret.

**Copying data back:** `pg_dump` the affected rows or tables from the restored
instance through the tunnel and load them into the live one, inside a
transaction, after checking them.

**Replacing the instance:** the instance belongs to aws-foundation. Point
`/platform/postgres/endpoint` (and `instance-id`) at the new instance there,
update `/mark8ly/production/marketplace-api/database-url`, then redeploy mark8ly
so every function and the backend task pick up the new host.

## Drill

`infra/aws/scripts/restore-test.sh production` restores the latest point into
a scratch `db.t4g.micro`, compares row counts with production (counts and the
newest order time only, no row content), and deletes the scratch instance on
exit, including on failure. It reads production and changes nothing there.

Run it at least once a quarter, and after any change to backups. Add a line
below each time.

### Drill log

| Date | Restore point | Minutes to available | Result | By |
|---|---|---|---|---|
| 2026-12-15 | latest restorable time, about 01:15 UTC | 10 | stores, products, orders, customer profiles, subscriptions and tenants match production (7 / 241 / 14 / 5 / 7 / 7); newest order identical | first drill |
