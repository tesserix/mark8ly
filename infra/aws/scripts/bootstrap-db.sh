#!/usr/bin/env bash
# Creates mark8ly's database and its app login on a foundation-owned instance, and stores the
# app's DSN in SSM (/mark8ly/<stage>/marketplace-api/database-url). Idempotent: an existing
# database or role is kept, and an existing role's password is never changed.
#
#   AWS_PROFILE=tesserix-prod bash infra/aws/scripts/bootstrap-db.sh production
#
# Run it before the first deploy of a stage. The migrations (run by the deploy) then create the
# schemas and tables as the master user; default privileges give the app role DML on them, the
# same grants development has. Connects through the NAT instance's SSM port-forward; no secret
# is printed or passed on a command line.
set -euo pipefail
stage=${1:?usage: bootstrap-db.sh <development|production>}
case "$stage" in development | production) ;; *) echo "unknown stage $stage" >&2; exit 1 ;; esac
export AWS_REGION=ap-south-1
db=mark8ly_marketplace_api
role=marketplace_app
dsn_param=/mark8ly/$stage/marketplace-api/database-url
port=15433

param() { aws ssm get-parameter --name "/platform/postgres/$1" --query Parameter.Value --output text; }
host=$(param endpoint)
secret_arn=$(param admin-secret-arn)
nat=$(aws ec2 describe-instances --filters "Name=vpc-id,Values=$(aws ssm get-parameter --name /platform/network/vpc-id --query Parameter.Value --output text)" \
  "Name=tag:Name,Values=*nat*" Name=instance-state-name,Values=running --query 'Reservations[0].Instances[0].InstanceId' --output text)
[ "$nat" != None ] || { echo "no running NAT instance in the stage VPC" >&2; exit 1; }

aws ssm start-session --target "$nat" --document-name AWS-StartPortForwardingSessionToRemoteHost \
  --parameters "host=$host,portNumber=5432,localPortNumber=$port" >/dev/null &
tunnel=$!
# The CLI starts session-manager-plugin as a child; stop both, or the tunnel outlives the script.
trap 'pkill -P "$tunnel" 2>/dev/null; kill "$tunnel" 2>/dev/null || true' EXIT
for _ in $(seq 1 30); do nc -z localhost $port 2>/dev/null && break; sleep 1; done

admin=$(aws secretsmanager get-secret-value --secret-id "$secret_arn" --query SecretString --output text)
export PGUSER PGPASSWORD
PGUSER=$(jq -r .username <<<"$admin")
PGPASSWORD=$(jq -r .password <<<"$admin")
unset admin
psql_at() { psql "host=localhost port=$port dbname=$1 sslmode=require" -X -v ON_ERROR_STOP=1 -q "${@:2}"; }

psql_at postgres <<SQL
SELECT 'CREATE DATABASE $db' WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = '$db')\gexec
REVOKE ALL ON DATABASE $db FROM PUBLIC;
SQL

if [ "$(psql_at postgres -At -c "SELECT 1 FROM pg_roles WHERE rolname = '$role'")" != 1 ]; then
  # New role: fresh password, straight into the role and the DSN parameter, never printed.
  export APP_PASSWORD
  APP_PASSWORD=$(openssl rand -hex 32)
  psql_at postgres <<SQL
\set pw \`printenv APP_PASSWORD\`
CREATE ROLE $role LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD :'pw';
SQL
  printf 'postgres://%s:%s@%s:5432/%s?sslmode=require' "$role" "$APP_PASSWORD" "$host" "$db" |
    aws ssm put-parameter --name "$dsn_param" --type SecureString --overwrite --value file:///dev/stdin >/dev/null
  unset APP_PASSWORD
  echo "created role $role and stored $dsn_param"
else
  aws ssm get-parameter --name "$dsn_param" --query Parameter.Name --output text >/dev/null ||
    { echo "role $role exists but $dsn_param is missing; set it by hand (stdin), do not reset the password here" >&2; exit 1; }
  echo "role $role exists; kept its password and $dsn_param"
fi

# The master user owns everything the migrations create; these defaults give the app DML on it.
psql_at "$db" <<SQL
GRANT CONNECT ON DATABASE $db TO $role;
GRANT USAGE ON SCHEMA public TO $role;
ALTER DEFAULT PRIVILEGES FOR ROLE $PGUSER GRANT USAGE ON SCHEMAS TO $role;
ALTER DEFAULT PRIVILEGES FOR ROLE $PGUSER GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO $role;
ALTER DEFAULT PRIVILEGES FOR ROLE $PGUSER GRANT SELECT, UPDATE, USAGE ON SEQUENCES TO $role;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO $role;
GRANT SELECT, UPDATE, USAGE ON ALL SEQUENCES IN SCHEMA public TO $role;
SQL
echo "bootstrap done for $stage ($db on $host)"
