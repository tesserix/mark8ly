import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

const certs = JSON.parse(readFileSync(new URL("../android-admin-certs.json", import.meta.url), "utf8"));

test("both stages list well-formed, unique SHA-256 fingerprints", () => {
  for (const stage of ["development", "production"]) {
    assert.ok(Array.isArray(certs[stage]), `${stage} must be an array`);
    for (const f of certs[stage]) assert.match(f, /^([0-9A-F]{2}:){31}[0-9A-F]{2}$/);
    assert.equal(new Set(certs[stage]).size, certs[stage].length, `${stage} has duplicates`);
  }
});

test("MarketplaceAdmin reads the fingerprints from SSM, not its 4 KB environment", () => {
  const config = readFileSync(new URL("../sst.config.ts", import.meta.url), "utf8");
  const lambdaEnv = config.slice(config.indexOf("const marketplaceEnv = {"), config.indexOf("};", config.indexOf("const marketplaceEnv = {")));
  assert.doesNotMatch(lambdaEnv, /WEBAUTHN_ANDROID_CERT_SHA256/);
  assert.match(config, /WEBAUTHN_ANDROID_CERT_SHA256: "webauthn\/android-certs"/);
});

// MarketplaceAdmin sat 7 bytes under AWS's 4096; turning on AI setup in prod put it at 4125.
// Promo ingest runs only with RUN_WORKERS (the ECS task), so the Lambda never reads the promo URL.
test("MarketplaceAdmin Lambda leaves out the promo catalog URL only the workers task uses", () => {
  const config = readFileSync(new URL("../sst.config.ts", import.meta.url), "utf8");
  const start = config.indexOf('"MarketplaceAdmin",');
  const adminLambda = config.slice(start, config.indexOf('MODE: "admin"', start));
  assert.doesNotMatch(adminLambda, /\.\.\.catalogEnv\b/);
  assert.match(adminLambda, /\.\.\.lambdaCatalogEnv\b/);
  assert.match(config, /CONSOLE_PROMO_CATALOG_URL: _workersOnly, \.\.\.lambdaCatalogEnv \} = catalogEnv/);
});
