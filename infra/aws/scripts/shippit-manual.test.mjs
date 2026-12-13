import test from "node:test";
import assert from "node:assert/strict";
import { shippitManualDeployment } from "./shippit-manual.mjs";
const target = { region: "ap-south-1", account: "737498657979" };
test("Shippit application roles can assume only a reader, never write tenant credentials", () => {
  const result = shippitManualDeployment(
    "development",
    { development: { enabled: true, fulfilment_enabled: false } },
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
