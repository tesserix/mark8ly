import test from "node:test";
import assert from "node:assert/strict";
import { shippitManualDeployment } from "./shippit-manual.mjs";
const target = { region: "ap-south-1", account: "737498657979" };
test("Shippit application roles can assume only a reader, never write tenant credentials", () => {
  const result = shippitManualDeployment(
    "development",
    { development: { enabled: true, fulfilment_enabled: false, store_id: "7b34fdba-71aa-4585-879c-1a6fa45022e6" } },
    target,
  );
  assert.deepEqual(result.readerPermissions, [
    { actions: ["sts:AssumeRole"], resources: [result.readerRole] },
  ]);
  assert.deepEqual(result.writerPolicy.Statement[0].Action, [
    "ssm:PutParameter",
  ]);
  assert.equal(
    result.writerPolicy.Statement[0].Condition.Bool["ssm:Overwrite"],
    "false",
  );
  assert.equal(result.readerPolicy.Statement[0].Resource, result.credentialARN);
  assert.ok(!JSON.stringify(result).includes("ssm:DeleteParameter"));
  assert.ok(!result.credentialARN.includes("/mark8ly/*"));
  assert.equal(result.fulfilment, false);
});
test("disabled deployment creates no application permission and rejects production activation", () => {
  assert.deepEqual(
    shippitManualDeployment(
      "development",
      { development: { enabled: false, fulfilment_enabled: false } },
      target,
    ).readerPermissions,
    [],
  );
  assert.throws(
    () =>
      shippitManualDeployment(
        "production",
        { production: { enabled: true, fulfilment_enabled: true } },
        target,
      ),
    /development-only/,
  );
  assert.throws(() =>
    shippitManualDeployment(
      "development",
      { development: { enabled: false, fulfilment_enabled: true } },
      target,
    ),
  );
});

test("only the demo store can provision staging credentials for checkout", async () => {
  const { readFileSync } = await import("node:fs");
  const manifest = JSON.parse(readFileSync(new URL("../shippit-manual.json", import.meta.url)));
  const result = shippitManualDeployment("development", manifest, target);
  assert.equal(result.fulfilment, true);
  assert.equal(result.environment.SHIPPIT_STORE_ID, "7b34fdba-71aa-4585-879c-1a6fa45022e6");
  assert.ok(result.credentialARN.includes("/shipping/7b34fdba-71aa-4585-879c-1a6fa45022e6/"));
  assert.equal(manifest.production.enabled, false);
  for (const store_id of [undefined, "*", "invalid"]) {
    assert.throws(() => shippitManualDeployment("development", {
      development: { ...manifest.development, store_id }
    }, target));
  }
});
