#!/bin/bash
# Copy mark8ly media from GCS (GKE prod, read-only) into a stage's S3 buckets.
# Reads prod: run by a person, after approval. Usage: copy-media.sh <stage> <media-bucket> <private-bucket>
set -euo pipefail
STAGE=${1:?stage}; MEDIA=${2:?media bucket}; PRIVATE=${3:?private bucket}
# The CLI profile for production is tesserix-prod, not tesserix-production.
case "$STAGE" in production | prod) profile=tesserix-prod ;; *) profile=tesserix-$STAGE ;; esac
export AWS_PROFILE=$profile AWS_REGION=ap-south-1
# shortcut: gcloud breaks on Python 3.13+ (ssl.PROTOCOL_TLSv1); pin an older one if present.
[ -z "${CLOUDSDK_PYTHON:-}" ] && [ -x /opt/homebrew/bin/python3.12 ] && export CLOUDSDK_PYTHON=/opt/homebrew/bin/python3.12
WORK=$(mktemp -d); trap 'rm -rf "$WORK"' EXIT

copy() { # gcs bucket, s3 bucket
  mkdir -p "$WORK/$1"
  gcloud storage cp -r "gs://$1/*" "$WORK/$1/" --quiet
  aws s3 sync "$WORK/$1" "s3://$2" --only-show-errors
  echo "$1 -> $2: gcs=$(gcloud storage ls -r "gs://$1/**" | grep -vc '/$') s3=$(aws s3 ls "s3://$2" --recursive | wc -l | tr -d ' ')"
}
copy tesseracthub-480811-mark8ly-media "$MEDIA"
copy tesseracthub-480811-mark8ly-artwork "$PRIVATE"
