#!/usr/bin/env bash
# Build the same ARM64 runtime as SST before the full update. Never publish
# a mutable tag as the input to the migration tasks.
set -euo pipefail
case "$STAGE:$ACCOUNT" in
  development:737498657979|production:838547582458) ;;
  *) exit 1 ;;
esac
test "$AWS_REGION" = ap-south-1
test "$(aws sts get-caller-identity --query Account --output text)" = "$ACCOUNT"
test "$(git rev-parse HEAD)" = "$DEPLOYMENT_SHA"
registry="$ACCOUNT.dkr.ecr.$AWS_REGION.amazonaws.com"
export DOCKER_CONFIG
DOCKER_CONFIG=$(mktemp -d)
trap 'rm -rf "$DOCKER_CONFIG"' EXIT
aws ecr get-login-password | docker login --username AWS --password-stdin "$registry" >&2
docker buildx build --platform linux/arm64 --target runtime --push \
  --metadata-file "$DOCKER_CONFIG/build.json" --tag "$registry/sst-asset:predeploy-$DEPLOYMENT_SHA" \
  -f ../../services/marketplace-api/Dockerfile ../.. >&2
digest=$(jq -er '."containerimage.digest" | select(test("^sha256:[a-f0-9]{64}$"))' "$DOCKER_CONFIG/build.json")
echo "$registry/sst-asset@$digest"
