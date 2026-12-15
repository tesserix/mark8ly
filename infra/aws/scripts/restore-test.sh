#!/usr/bin/env bash
# Restore drill for the stage's Postgres: restores the latest restorable point into a scratch
# instance, compares row counts with the live database, then deletes the scratch instance.
# Read-only against the live database. Nothing secret is printed or passed on a command line.
#
#   AWS_PROFILE=tesserix-prod bash infra/aws/scripts/restore-test.sh production
#
# Takes 20-40 minutes, mostly the restore. Record the printed result in
# docs/runbooks/database-restore.md ("Drill log").
set -euo pipefail
stage=${1:?usage: restore-test.sh production}
# Production only: development's instance is shared with other products and sleeps.
[ "$stage" = production ] || { echo "restore drills run against production only" >&2; exit 1; }
export AWS_REGION=ap-south-1
db=mark8ly_marketplace_api
scratch=mark8ly-restore-drill-$(date -u +%Y%m%d%H%M)
live_port=15434
scratch_port=15435

# Same parameters sst.config.ts reads for the stage's shared instance.
prefix=/platform/postgres
param() { aws ssm get-parameter --name "$prefix/$1" --query Parameter.Value --output text; }
src=$(param instance-id)
read -r subnet_group sg pg < <(aws rds describe-db-instances --db-instance-identifier "$src" \
  --query 'DBInstances[0].[DBSubnetGroup.DBSubnetGroupName,VpcSecurityGroups[0].VpcSecurityGroupId,DBParameterGroups[0].DBParameterGroupName]' --output text)

tunnels=()
cleanup() {
  for t in "${tunnels[@]}"; do pkill -P "$t" 2>/dev/null; kill "$t" 2>/dev/null || true; wait "$t" 2>/dev/null || true; done
  if aws rds describe-db-instances --db-instance-identifier "$scratch" >/dev/null 2>&1; then
    echo "deleting $scratch"
    aws rds delete-db-instance --db-instance-identifier "$scratch" --skip-final-snapshot --delete-automated-backups >/dev/null
  fi
}
trap cleanup EXIT

start=$(date +%s)
restore_time=$(aws rds describe-db-instances --db-instance-identifier "$src" --query 'DBInstances[0].LatestRestorableTime' --output text)
echo "restoring $src (latest restorable time) into $scratch"
aws rds restore-db-instance-to-point-in-time \
  --source-db-instance-identifier "$src" --target-db-instance-identifier "$scratch" \
  --use-latest-restorable-time --db-instance-class db.t4g.micro \
  --db-subnet-group-name "$subnet_group" --vpc-security-group-ids "$sg" --db-parameter-group-name "$pg" \
  --no-multi-az --no-publicly-accessible --no-deletion-protection --backup-retention-period 0 \
  --tags Key=purpose,Value=restore-drill Key=product,Value=mark8ly >/dev/null
aws rds wait db-instance-available --db-instance-identifier "$scratch"
ready=$(date +%s)
echo "available after $(( (ready - start) / 60 )) min"

live_host=$(param endpoint)
scratch_host=$(aws rds describe-db-instances --db-instance-identifier "$scratch" --query 'DBInstances[0].Endpoint.Address' --output text)
nat=$(aws ec2 describe-instances --filters "Name=vpc-id,Values=$(aws ssm get-parameter --name /platform/network/vpc-id --query Parameter.Value --output text)" \
  "Name=tag:Name,Values=*nat*" Name=instance-state-name,Values=running --query 'Reservations[0].Instances[0].InstanceId' --output text)
[ "$nat" != None ] || { echo "no running NAT instance in the stage VPC" >&2; exit 1; }
for pair in "$live_host:$live_port" "$scratch_host:$scratch_port"; do
  aws ssm start-session --target "$nat" --document-name AWS-StartPortForwardingSessionToRemoteHost \
    --parameters "host=${pair%:*},portNumber=5432,localPortNumber=${pair#*:}" >/dev/null &
  tunnels+=($!)
done
for p in $live_port $scratch_port; do for _ in $(seq 1 30); do nc -z localhost "$p" 2>/dev/null && break; sleep 1; done; done

# The scratch copy keeps the master password it had at the restore point.
admin=$(aws secretsmanager get-secret-value --secret-id "$(param admin-secret-arn)" --query SecretString --output text)
export PGUSER PGPASSWORD
PGUSER=$(jq -r .username <<<"$admin")
PGPASSWORD=$(jq -r .password <<<"$admin")
unset admin

# Counts and newest timestamps only: no row content leaves the database.
query="SELECT 'stores', count(*)::text FROM stores
UNION ALL SELECT 'products', count(*)::text FROM products
UNION ALL SELECT 'orders', count(*)::text FROM orders
UNION ALL SELECT 'customer_profiles', count(*)::text FROM customer_profiles
UNION ALL SELECT 'store_subscriptions', count(*)::text FROM store_subscriptions
UNION ALL SELECT 'tenants', count(*)::text FROM platform.tenants
UNION ALL SELECT 'newest_order', coalesce(max(created_at)::text, '-') FROM orders"
run() { psql "host=localhost port=$1 dbname=$db sslmode=require" -X -At -F '|' -v ON_ERROR_STOP=1 -c "$query"; }
live=$(run $live_port)
restored=$(run $scratch_port)

echo
echo "restore point: $restore_time (latest restorable time when the drill started)"
printf '%-20s %-28s %-28s\n' table live restored
paste -d'|' <(echo "$live") <(echo "$restored" | cut -d'|' -f2) | while IFS='|' read -r t l r; do
  printf '%-20s %-28s %-28s\n' "$t" "$l" "$r"
done
[ -n "$restored" ] && echo "result: restore readable; available in $(( (ready - start) / 60 )) min"
