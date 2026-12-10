#!/usr/bin/env bash
# Copy GKE prod Postgres (CNPG mark8ly-postgres) into AWS prod-postgres: verify every table and
# sequence, migrate, seed reference data, import OpenFGA roles, point media URLs at the CDN, and time
# every step. Used for rehearsals and the cutover (docs/aws-cutover.md). Reads prod: run by a person.
# Data streams through memory; nothing is written to disk and no secret is printed.
#
#   bash copy-db.sh                    # refuses if the AWS DB already holds stores
#   ALLOW_REPLACE=1 bash copy-db.sh    # replace a previous copy (rehearsal, or the cutover itself)
#   RESUME=migrate bash copy-db.sh     # copy already in place: continue from the migrations
#
# Leaves the Backend at 0 tasks: with real data loaded, its crons would email real merchants and
# call live Stripe. Start it in the cutover (docs/aws-cutover.md), or reset-db.sh after a rehearsal.
set -euo pipefail
export AWS_PROFILE=tesserix-prod AWS_REGION=ap-south-1
repo=$(cd "$(dirname "$0")/../../../.." && pwd)
C=mark8ly-production-ClusterCluster-bceombeb
db=mark8ly_marketplace_api
app=marketplace_app
port=15434
t0=$(date +%s); step=$t0
log() { local n; n=$(date +%s); echo "[$((n - t0))s total, +$((n - step))s] $*"; step=$n; }

[ "$(aws sts get-caller-identity --query Account --output text)" = 838547582458 ] || { echo "not the prod account" >&2; exit 1; }
[ "$(kubectl config current-context)" = gke_tesseracthub-480811_asia-south1_tesseract-prod-in-gke ] || { echo "not the prod GKE context" >&2; exit 1; }
pod=$(kubectl -n mark8ly get cluster.postgresql.cnpg.io mark8ly-postgres -o jsonpath='{.status.currentPrimary}')
src() { kubectl -n mark8ly exec -i "$pod" -c postgres -- "$@"; }
# Dump fully into memory first (dumps are ~30 MB, plain SQL has no NUL bytes): a GKE exec stream
# that waits on the slower AWS restore stalls and breaks. retry: the exec can still drop.
restore() {
  local sql n
  for n in 1 2 3; do sql=$(src pg_dump -U postgres --no-owner --no-privileges "$1") && [ -n "$sql" ] && break
    echo "dump of $1 failed (try $n)" >&2; sql=; sleep 5; done
  [ -n "$sql" ] || { echo "could not dump $1" >&2; exit 1; }
  printf '%s\n' "$sql" | nostat | dst "$2" --single-transaction >/dev/null
}
# pg_stat_statements: not needed on RDS and its CREATE EXTENSION line is noise.
nostat() { grep -v -E '^(CREATE EXTENSION IF NOT EXISTS pg_stat_statements|COMMENT ON EXTENSION pg_stat_statements)'; }

# --- tunnel and master login (same as bootstrap-db.sh) ---
param() { aws ssm get-parameter --name "/platform/postgres/$1" --query Parameter.Value --output text; }
host=$(param endpoint)
vpc=$(aws ssm get-parameter --name /platform/network/vpc-id --query Parameter.Value --output text)
nat=$(aws ec2 describe-instances --filters "Name=vpc-id,Values=$vpc" "Name=tag:Name,Values=*nat*" Name=instance-state-name,Values=running \
  --query 'Reservations[0].Instances[0].InstanceId' --output text)
[ "$nat" != None ] || { echo "no running NAT instance" >&2; exit 1; }
aws ssm start-session --target "$nat" --document-name AWS-StartPortForwardingSessionToRemoteHost \
  --parameters "host=$host,portNumber=5432,localPortNumber=$port" >/dev/null &
tunnel=$!
trap 'pkill -P "$tunnel" 2>/dev/null; kill "$tunnel" 2>/dev/null || true' EXIT
for _ in $(seq 1 30); do nc -z localhost $port 2>/dev/null && break; sleep 1; done
admin=$(aws secretsmanager get-secret-value --secret-id "$(param admin-secret-arn)" --query SecretString --output text)
export PGUSER PGPASSWORD PGHOST=localhost PGPORT=$port PGSSLMODE=require PGTZ=UTC # same zone both sides, or timestamptz digests differ
PGUSER=$(jq -r .username <<<"$admin"); PGPASSWORD=$(jq -r .password <<<"$admin"); unset admin
dst() { psql -X -q -v ON_ERROR_STOP=1 -d "$1" "${@:2}"; }
log "tunnel up"

if [ "${RESUME:-}" != migrate ]; then
# --- guard: never replace a database that holds stores unless asked ---
stores=$(dst postgres -At -c "SELECT 1 FROM pg_database WHERE datname='$db'")
if [ "$stores" = 1 ]; then
  n=$(dst "$db" -At -c "SELECT CASE WHEN to_regclass('platform.stores') IS NULL THEN 0 ELSE (SELECT count(*) FROM platform.stores) END")
  [ "$n" = 0 ] || [ "${ALLOW_REPLACE:-}" = 1 ] || { echo "AWS $db holds $n stores; set ALLOW_REPLACE=1 to replace it" >&2; exit 1; }
fi

# --- stop the Backend (crons, outbox drainers) ---
aws ecs update-service --cluster $C --service Backend --desired-count 0 >/dev/null
aws ecs wait services-stable --cluster $C --services Backend
log "Backend at 0"

# --- fresh target databases ---
dst postgres <<SQL
DROP DATABASE IF EXISTS $db WITH (FORCE);
CREATE DATABASE $db;
REVOKE ALL ON DATABASE $db FROM PUBLIC;
DROP DATABASE IF EXISTS platform_scratch WITH (FORCE);
CREATE DATABASE platform_scratch;
DROP DATABASE IF EXISTS openfga_scratch WITH (FORCE);
CREATE DATABASE openfga_scratch;
SQL
dst "$db" <<SQL
GRANT CONNECT ON DATABASE $db TO $app;
ALTER DEFAULT PRIVILEGES FOR ROLE $PGUSER GRANT USAGE ON SCHEMAS TO $app;
ALTER DEFAULT PRIVILEGES FOR ROLE $PGUSER GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO $app;
ALTER DEFAULT PRIVILEGES FOR ROLE $PGUSER GRANT SELECT, UPDATE, USAGE ON SEQUENCES TO $app;
SQL
log "target databases created"

# --- copy ---
restore mark8ly_marketplace_api "$db"
log "marketplace restored"
restore mark8ly_platform_api platform_scratch
dst platform_scratch -c "ALTER SCHEMA public RENAME TO platform"
pg_dump --no-owner --no-privileges -n platform -d platform_scratch | dst "$db" --single-transaction >/dev/null
log "platform restored into schema platform"
restore mark8ly_openfga openfga_scratch
log "openfga restored (scratch, for authz-import)"

# --- verify: per-table row count and content digest, sequences ---
inv=$(cat <<'SQL'
BEGIN TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY;
SELECT format($q$SELECT %L||chr(9)||%L||chr(9)||count(*)||chr(9)||md5(coalesce(string_agg(h,$$$$ ORDER BY h),$$$$)) FROM (SELECT md5((to_jsonb(t) - $$synced_at$$)::text) h FROM %I.%I t) x;$q$, schemaname, tablename, schemaname, tablename)
FROM pg_tables WHERE schemaname = :'s' ORDER BY tablename
\gexec
SELECT :'s'||chr(9)||$$seq:$$||sequencename||chr(9)||coalesce(last_value,0)||chr(9)||$$-$$ FROM pg_sequences WHERE schemaname = :'s' ORDER BY sequencename;
COMMIT;
SQL
)
out=$(mktemp -d)
src env PGTZ=UTC psql -U postgres -X -qAt -v s=public -d mark8ly_marketplace_api <<<"$inv" | grep -v $'\tplatform_request_nonces\t' >"$out/src-m"
src env PGTZ=UTC psql -U postgres -X -qAt -v s=public -d mark8ly_platform_api <<<"$inv" | sed 's/^public/platform/' >"$out/src-p"
dst "$db" -At -v s=public <<<"$inv" | grep -v $'\tplatform_request_nonces\t' >"$out/dst-m"
dst "$db" -At -v s=platform <<<"$inv" >"$out/dst-p"
fail=0
for k in m p; do
  t=$(wc -l <"$out/src-$k" | tr -d ' ')
  if diff -q "$out/src-$k" "$out/dst-$k" >/dev/null; then echo "match  $k: $t tables+sequences identical"
  else echo "DIFF   $k:"; diff "$out/src-$k" "$out/dst-$k" | cut -f1-3 | head -20; fail=1; fi
done
rows=$(cat "$out"/src-* | awk -F'\t' '$2 !~ /^seq:/ {s+=$3} END {print s}')
rm -rf "$out"
log "verified ($rows rows)"
[ $fail = 0 ] || { echo "verification failed; Backend left at 0" >&2; exit 1; }
else
  # RESUME=migrate: the copy is already in place; only continue over a stopped Backend.
  [ "$(aws ecs describe-services --cluster $C --services Backend --query 'services[0].desiredCount' --output text)" = 0 ] ||
    { echo "Backend is running; RESUME only continues a stopped rehearsal" >&2; exit 1; }
  rows="(copied earlier)"
  log "resuming at migrate"
fi

# --- migrate (GKE is behind the AWS code), then reference data (idempotent) ---
net=$(aws ecs describe-services --cluster $C --services Backend --query 'services[0].networkConfiguration' --output json)
for task in MarketplaceMigrate PlatformMigrate PlatformSeed; do
  arn=$(aws ecs run-task --cluster $C --task-definition $C-$task --launch-type FARGATE --network-configuration "$net" --query 'tasks[0].taskArn' --output text)
  aws ecs wait tasks-stopped --cluster $C --tasks "$arn"
  code=$(aws ecs describe-tasks --cluster $C --tasks "$arn" --query 'tasks[0].containers[0].exitCode' --output text)
  [ "$code" = 0 ] || { echo "$task exit $code" >&2; exit 1; }
  log "$task done"
done

# --- roles: OpenFGA tuples -> tenant_members/store_members (prod has no AuthzImport task) ---
enc=$(jq -rn --arg p "$PGPASSWORD" '$p|@uri')
(cd "$repo/services/marketplace-api" &&
  OPENFGA_DATABASE_URL="postgres://$PGUSER:$enc@localhost:$port/openfga_scratch?sslmode=require" \
  DATABASE_URL="postgres://$PGUSER:$enc@localhost:$port/$db?sslmode=require" \
  go run ./cmd/authz-import)
unset enc
log "authz-import done"

# --- app grants on everything, then drop scratch ---
dst "$db" <<SQL
GRANT USAGE ON SCHEMA public, platform TO $app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public, platform TO $app;
GRANT SELECT, UPDATE, USAGE ON ALL SEQUENCES IN SCHEMA public, platform TO $app;
SQL

dst postgres -c "DROP DATABASE platform_scratch WITH (FORCE)" -c "DROP DATABASE openfga_scratch WITH (FORCE)"
log "grants applied; scratch dropped"

# --- media URLs: GCS links -> cdn.mark8ly.com (the objects are copied by copy-media.sh) ---
dst "$db" -v to=https://cdn.mark8ly.com -f "$repo/infra/aws/scripts/rewrite-media-urls.sql"
log "media URLs rewritten"

links=$(dst "$db" -At -c "SELECT count(*) FROM (SELECT owner_user_id FROM platform.tenants UNION SELECT accepted_by_user_id FROM platform.invitations WHERE accepted_at IS NOT NULL) u")
echo "DONE in $(( $(date +%s) - t0 ))s. Rows copied: $rows. Users to link (link-users.sh): $links."
echo "Backend is at 0 on purpose: start it in the cutover, or run reset-db.sh after a rehearsal."
