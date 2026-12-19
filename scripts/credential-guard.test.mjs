import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";

const tracked = execFileSync("git", ["ls-files", "-z"], { encoding: "utf8", maxBuffer: 8 << 20 }).split("\0").filter(Boolean);
test("operator tests receive credentials at runtime", () => {
  for (const path of tracked.filter(p => /\/tests\/operator\/.*\.tsx?$/.test(p))) {
    const source = readFileSync(path, "utf8");
    const bad = /(?:api[-_]?key|secret|password|token)[^\n]{0,90}\.fill\(\s*["'`][^"'`]{8,}/i;
    assert.ok(!bad.test(source), "Replace hardcoded credential input in " + path);
    assert.ok(!/(?:PASSWORD|SECRET|API_KEY|TOKEN)\s*(?:=|\?\?|\|\|)\s*["'`][^"'`]{8,}/.test(source), "Remove credential fallback in " + path);
  }
});

test("no mobile credential bundles in the index", () => {
  for (const path of tracked) {
    assert.ok(!/(?:^|\/)(google-services\.json|GoogleService-Info\.plist|[^/]+\.(?:p8|p12|jks|keystore|mobileprovision))$/i.test(path), "Use build secrets for " + path);
  }
});

import { spawnSync } from "node:child_process";
import { existsSync, mkdtempSync, rmSync } from "node:fs";
import { join, resolve } from "node:path";
import { tmpdir } from "node:os";
import { randomUUID } from "node:crypto";

test("Android builds get only their own temporary config and clean up on failure", () => {
  const cwd = mkdtempSync(join(tmpdir(), "mobile-config-test-"));
  const script = resolve("scripts/with-android-config.sh");
  const file = join(cwd, ".eas-android-input.json");
  const client = {client_info: {android_client_info: {package_name: "com.mark8ly.admin"}}, api_key: [{current_key: randomUUID()}]};
  const run = (clients, status = 0) => spawnSync("bash", [script, "bash", "-c",
    'test -s .eas-android-input.json && test -z "$MOBILE_ADMIN_GOOGLE_SERVICES_JSON" || exit 7; exit ' + status], {
    cwd,
    env: { PATH: process.env.PATH, MOBILE_ADMIN_GOOGLE_SERVICES_JSON: JSON.stringify({client:clients,project_info:{project_number:"1"}}) },
  }).status;
  try {
    assert.equal(run([client]), 0);
    assert.equal(existsSync(file), false);
    assert.equal(run([client], 9), 9);
    assert.equal(existsSync(file), false);
    assert.notEqual(run([client, client]), 0);
    assert.equal(existsSync(file), false);
    // A full Firebase download lists other apps too: only ours reaches the build.
    const other = {client_info: {android_client_info: {package_name: "com.example.other"}}, api_key: [{current_key: randomUUID()}]};
    const kept = spawnSync("bash", [script, "node", "-e", 'const c=require("./.eas-android-input.json").client;process.exit(c.length===1&&c[0].client_info.android_client_info.package_name==="com.mark8ly.admin"?0:8)'], {
      cwd, env: { PATH: process.env.PATH, MOBILE_ADMIN_GOOGLE_SERVICES_JSON: JSON.stringify({client:[other, client],project_info:{project_number:"1"}}) },
    }).status;
    assert.equal(kept, 0);
    assert.notEqual(run([other]), 0);
  } finally {
    rmSync(cwd, {recursive:true, force:true});
  }
});

test("Go tests avoid provider-shaped payment secrets", () => {
  for (const path of tracked.filter(p => p.endsWith("_test.go"))) {
    assert.ok(!/\b[rs]k_(?:live|test)_[A-Za-z0-9]{20,}/.test(readFileSync(path, "utf8")),
      "Use a synthetic provider-neutral fixture in " + path);
  }
});
