import { test } from "node:test";
import assert from "node:assert/strict";
import { buildEnvironment } from "./build-environment.mjs";

test("site build state excludes operator credentials while preserving runtime references and public configuration", () => {
  const original = {
    PATH: "/usr/bin",
    SST: "1",
    NODE_ENV: "production",
    SSM_ENV: "INTERNAL_AUTH_SECRET=/mark8ly/development/internal-auth-secret",
    NEXT_PUBLIC_POSTHOG_KEY: "synthetic-publishable-key",
    AWS_ACCESS_KEY_ID: "synthetic-access-id",
    AWS_SECRET_ACCESS_KEY: "synthetic-private-key",
    AWS_SESSION_TOKEN: "synthetic-session",
    GH_TOKEN: "synthetic-github-token",
    CLOUDFLARE_API_TOKEN: "synthetic-cloudflare-token",
    DEV_RECIPIENTS: '["test@example.invalid"]',
  };
  const safe = buildEnvironment(original);
  assert.deepEqual(safe, {
    PATH: "/usr/bin",
    SST: "1",
    NODE_ENV: "production",
    SSM_ENV: original.SSM_ENV,
    NEXT_PUBLIC_POSTHOG_KEY: original.NEXT_PUBLIC_POSTHOG_KEY,
  });
  assert.equal(original.AWS_SECRET_ACCESS_KEY, "synthetic-private-key");
  assert.deepEqual(buildEnvironment(undefined), {});
});
