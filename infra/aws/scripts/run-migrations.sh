#!/usr/bin/env bash
# Runs the schema migrations and reference seed as one-off Fargate tasks, in order, from each
# task's newest definition, and fails on the first non-zero exit. Used by deploy-aws.yml before
# the rollout when the commit changes the schema or reference seed (either stage; see
# migrate-first.mjs), and after every deploy (no-op once current).
# Env: STAGE, ACCOUNT. Prints nothing secret.
set -euo pipefail
: "${STAGE:?}" "${ACCOUNT:?}"
cluster=$(aws ecs list-clusters --query "clusterArns[?contains(@, 'mark8ly-${STAGE}-')] | [0]" --output text)
backend=$(aws ecs list-services --cluster "$cluster" --query "serviceArns[?contains(@, 'Backend')] | [0]" --output text)
if [ "$cluster" = None ] || [ "$backend" = None ]; then
  echo "no ${STAGE} cluster/Backend yet: nothing to migrate before the first deploy"
  exit 0
fi
network=$(aws ecs describe-services --cluster "$cluster" --services "$backend" --query 'services[0].networkConfiguration' --output json)
input=$(mktemp); chmod 600 "$input"; trap 'rm -f "$input"' EXIT
for task in MarketplaceMigrate PlatformMigrate PlatformSeed; do
  if [ -n "${PREDEPLOY_IMAGE:-}" ]; then
    test "$STAGE" = development
    test "$ACCOUNT" = 737498657979
    family="${cluster##*/}-$task"
    # AWS CLI 2.43 reads --cli-input-json files twice, so stdin arrives empty; use a private file.
    aws ecs describe-task-definition --task-definition "$family" --query taskDefinition --output json |
      node "$(dirname "$0")/dev-migration-task.mjs" "${cluster##*/}" "$task" "$PREDEPLOY_IMAGE" >"$input"
    def=$(aws ecs register-task-definition --cli-input-json "file://$input" --query taskDefinition.taskDefinitionArn --output text)
  elif [ "$STAGE" = development ]; then
    def=$(aws ecs describe-task-definition --task-definition "${cluster##*/}-$task" --query taskDefinition.taskDefinitionArn --output text)
  else
    def=$(aws ecs list-task-definitions --sort DESC --query 'taskDefinitionArns' --output text | tr '\t' '\n' | grep -- "-${task}:" | head -1)
  fi
  test -n "$def" || { echo "::error::no task definition for $task"; exit 1; }
  if [ "$STAGE" = development ]; then
    image=$(aws ecs describe-task-definition --task-definition "$def" --query 'taskDefinition.containerDefinitions[0].image' --output text)
    test "${image%%/*}" = "$ACCOUNT.dkr.ecr.ap-south-1.amazonaws.com" || { echo "::error::Unexpected dev task registry"; exit 1; }
    repository=${image#*/}; repository=${repository%@*}
    digest=${image##*@}
    aws ecr describe-images --repository-name "$repository" --image-ids "imageDigest=$digest" --query 'imageDetails[0].imageDigest' --output text >/dev/null
  fi
  arn=$(aws ecs run-task --cluster "$cluster" --task-definition "$def" --launch-type FARGATE \
    --network-configuration "$network" --query 'tasks[0].taskArn' --output text)
  aws ecs wait tasks-stopped --cluster "$cluster" --tasks "$arn"
  code=$(aws ecs describe-tasks --cluster "$cluster" --tasks "$arn" --query 'tasks[0].containers[0].exitCode' --output text)
  echo "$task exit code: $code"
  test "$code" = "0" || { echo "::error::$task failed (exit $code); see its CloudWatch logs"; exit 1; }
done
