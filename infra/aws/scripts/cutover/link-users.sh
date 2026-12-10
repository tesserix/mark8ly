#!/usr/bin/env bash
# Gives every existing seller (store owners and accepted team invitations) a Cognito sign-in and
# emails each a password reset code, by running the LinkUser task once per person. Run after
# copy-db.sh. Without SEND=1 it only lists who would be emailed (masked).
#   bash link-users.sh           # dry run: list
#   SEND=1 bash link-users.sh    # create sign-ins and send the reset emails (real customers)
#   SKIP='<user id> <user id>'   # leave these ids out (e.g. a stale duplicate of an email)
set -euo pipefail
export AWS_PROFILE=tesserix-prod AWS_REGION=ap-south-1
C=mark8ly-production-ClusterCluster-bceombeb
db=mark8ly_marketplace_api
port=15438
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

# One row per user id: the owner email for owners, else the accepted invitation's email.
list=$(psql -X -qAt -F $'\t' -d "$db" -c "
  SELECT DISTINCT ON (user_id) user_id, lower(email) FROM (
    SELECT owner_user_id AS user_id, owner_email AS email, 0 AS pref FROM platform.tenants
    UNION ALL
    SELECT accepted_by_user_id, email, 1 FROM platform.invitations WHERE accepted_at IS NOT NULL
  ) u WHERE user_id IS NOT NULL AND email <> '' ORDER BY user_id, pref")
[ -n "$list" ] || { echo "no users found; did copy-db.sh run?" >&2; exit 1; }
for id in ${SKIP:-}; do list=$(awk -F'\t' -v id="$id" '$1 != id' <<<"$list"); done
dups=$(cut -f2 <<<"$list" | sort | uniq -d | wc -l | tr -d ' ')
[ "$dups" = 0 ] || { echo "$dups email(s) map to more than one user id; LinkUser links an email once. Pick the live id and SKIP the others." >&2; cut -f2 <<<"$list" | sort | uniq -d | while read -r e; do awk -F'\t' -v e="$e" '$2==e {print "  " substr(e,1,2) "***@" substr(e,index(e,"@")+1) "  (" $1 ")"}' <<<"$list"; done >&2; exit 1; }
n=$(wc -l <<<"$list" | tr -d ' ')
echo "$n users:"; while IFS=$'\t' read -r id email; do echo "  ${email:0:2}***@${email#*@}  ($id)"; done <<<"$list"
[ "${SEND:-}" = 1 ] || { echo "dry run. SEND=1 to create the sign-ins and email $n reset codes."; exit 0; }

net=$(aws ecs describe-services --cluster $C --services Backend --query 'services[0].networkConfiguration' --output json)
cname=$(aws ecs describe-task-definition --task-definition $C-LinkUser --query 'taskDefinition.containerDefinitions[0].name' --output text)
fail=0
while IFS=$'\t' read -r id email; do
  ov=$(jq -cn --arg n "$cname" --arg e "$email" --arg i "$id" '{containerOverrides:[{name:$n,command:["/usr/local/bin/link-user","--email",$e,"--user-id",$i]}]}')
  arn=$(aws ecs run-task --cluster $C --task-definition $C-LinkUser --launch-type FARGATE --network-configuration "$net" --overrides "$ov" --query 'tasks[0].taskArn' --output text)
  aws ecs wait tasks-stopped --cluster $C --tasks "$arn"
  code=$(aws ecs describe-tasks --cluster $C --tasks "$arn" --query 'tasks[0].containers[0].exitCode' --output text)
  echo "  ${email:0:2}***@${email#*@}: exit $code"; [ "$code" = 0 ] || fail=1
done <<<"$list"
[ $fail = 0 ] || { echo "some links failed; see the LinkUser task logs. Reruns are safe (and resend the code)." >&2; exit 1; }
echo "linked $n users; each was emailed a reset code"
