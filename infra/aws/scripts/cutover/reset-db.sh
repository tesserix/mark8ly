#!/usr/bin/env bash
# Undo a rehearsal copy-db.sh, or clear smoke-test data: replace the AWS prod database with an
# empty, migrated, seeded one and start the Backend again. Refuses while the Backend runs, so it
# can't wipe a live, cut-over database by accident (stop it first only if that's really meant).
# Does not touch Cognito users or S3 objects created by tests.
set -euo pipefail
export AWS_PROFILE=tesserix-prod AWS_REGION=ap-south-1
C=mark8ly-production-ClusterCluster-bceombeb
db=mark8ly_marketplace_api
app=marketplace_app
port=15435
[ "$(aws sts get-caller-identity --query Account --output text)" = 838547582458 ] || { echo "not the prod account" >&2; exit 1; }

param() { aws ssm get-parameter --name "/platform/postgres/$1" --query Parameter.Value --output text; }
host=$(param endpoint)
vpc=$(aws ssm get-parameter --name /platform/network/vpc-id --query Parameter.Value --output text)
nat=$(aws ec2 describe-instances --filters "Name=vpc-id,Values=$vpc" "Name=tag:Name,Values=*nat*" Name=instance-state-name,Values=running \
  --query 'Reservations[0].Instances[0].InstanceId' --output text)
aws ssm start-session --target "$nat" --document-name AWS-StartPortForwardingSessionToRemoteHost \
  --parameters "host=$host,portNumber=5432,localPortNumber=$port" >/dev/null &
tunnel=$!
trap 'pkill -P "$tunnel" 2>/dev/null; kill "$tunnel" 2>/dev/null || true' EXIT
for _ in $(seq 1 30); do nc -z localhost $port 2>/dev/null && break; sleep 1; done
admin=$(aws secretsmanager get-secret-value --secret-id "$(param admin-secret-arn)" --query SecretString --output text)
export PGUSER PGPASSWORD PGHOST=localhost PGPORT=$port PGSSLMODE=require
PGUSER=$(jq -r .username <<<"$admin"); PGPASSWORD=$(jq -r .password <<<"$admin"); unset admin
dst() { psql -X -q -v ON_ERROR_STOP=1 -d "$1" "${@:2}"; }

[ "$(aws ecs describe-services --cluster $C --services Backend --query 'services[0].desiredCount' --output text)" = 0 ] ||
  { echo "Backend is running: stop it first (aws ecs update-service --cluster $C --service Backend --desired-count 0)" >&2; exit 1; }

dst postgres <<SQL
DROP DATABASE IF EXISTS $db WITH (FORCE);
CREATE DATABASE $db;
REVOKE ALL ON DATABASE $db FROM PUBLIC;
DROP DATABASE IF EXISTS platform_scratch WITH (FORCE);
DROP DATABASE IF EXISTS openfga_scratch WITH (FORCE);
SQL
dst "$db" <<SQL
GRANT CONNECT ON DATABASE $db TO $app;
GRANT USAGE ON SCHEMA public TO $app;
ALTER DEFAULT PRIVILEGES FOR ROLE $PGUSER GRANT USAGE ON SCHEMAS TO $app;
ALTER DEFAULT PRIVILEGES FOR ROLE $PGUSER GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO $app;
ALTER DEFAULT PRIVILEGES FOR ROLE $PGUSER GRANT SELECT, UPDATE, USAGE ON SEQUENCES TO $app;
SQL
echo "empty database created"

net=$(aws ecs describe-services --cluster $C --services Backend --query 'services[0].networkConfiguration' --output json)
for task in MarketplaceMigrate PlatformMigrate PlatformSeed; do
  arn=$(aws ecs run-task --cluster $C --task-definition $C-$task --launch-type FARGATE --network-configuration "$net" --query 'tasks[0].taskArn' --output text)
  aws ecs wait tasks-stopped --cluster $C --tasks "$arn"
  code=$(aws ecs describe-tasks --cluster $C --tasks "$arn" --query 'tasks[0].containers[0].exitCode' --output text)
  [ "$code" = 0 ] || { echo "$task exit $code" >&2; exit 1; }
  echo "$task done"
done

aws ecs update-service --cluster $C --service Backend --desired-count 1 >/dev/null
aws ecs wait services-stable --cluster $C --services Backend
echo "wiped; Backend running on the empty database"
