#!/usr/bin/env bash
# EAS uploads the untracked public Android client configuration with the build.
# The repository contains no configuration bundle or service account key.
set -euo pipefail
umask 077
: "${MOBILE_ADMIN_GOOGLE_SERVICES_JSON:?Missing Android client configuration}"
input=.eas-android-input.json
set -C
: > "$input"
trap 'rm -f -- "$input"' EXIT
node - "$input" <<'NODE'
const fs = require('node:fs');
let config;
try {
  config = JSON.parse(process.env.MOBILE_ADMIN_GOOGLE_SERVICES_JSON);
} catch {
  throw new Error("Invalid Android configuration");
}
// A Firebase download lists every Android app in the project; keep only ours.
const ours = (config?.client ?? []).filter(
  (c) => c?.client_info?.android_client_info?.package_name === 'com.mark8ly.admin',
);
if (ours.length !== 1 || !ours[0]?.api_key?.[0]?.current_key ||
    !config.project_info?.project_number || config.private_key) {
  throw new Error('Expected exactly one Mark8ly Android Firebase client');
}
config.client = ours;
fs.writeFileSync(process.argv[2], JSON.stringify(config));
NODE
unset MOBILE_ADMIN_GOOGLE_SERVICES_JSON
"$@"
