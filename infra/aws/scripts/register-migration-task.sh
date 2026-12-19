#!/usr/bin/env bash
# The AWS CLI can read file:// inputs multiple times during parameter
# processing. A pipe at /dev/stdin returns EOF on the second read.
set -euo pipefail
umask 077
input=$(mktemp)
trap 'rm -f "$input"' EXIT
cat > "$input"
aws ecs register-task-definition --cli-input-json "file://$input" \
  --query taskDefinition.taskDefinitionArn --output text "$@"
