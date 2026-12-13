import { test } from "node:test";
import assert from "node:assert/strict";
import { shippitSandboxDeployment } from "./shippit-sandbox.mjs";

const ctx = { region: "ap-south-1", account: "737498657979" };
const name = "/mark8ly/development/tenants/11111111-1111-4111-8111-111111111111/shipping/22222222-2222-4222-8222-222222222222/33333333-3333-4333-8333-333333333333/shippit/test/api-key";
test("Shippit staging grants exact read-only access to tenant parameters", () => {
  const config = shippitSandboxDeployment("development", { development: [name] }, ctx);
  assert.equal(config.environment.SHIPPIT_SANDBOX_PARAMETERS, JSON.stringify([name]));
  assert.deepEqual(config.permissions, [{ actions: ["ssm:GetParameter"], resources: [`arn:aws:ssm:ap-south-1:737498657979:parameter${name}`] }]);
});
test("Shippit refuses production activation, foreign paths and duplicate scopes", () => {
  assert.throws(() => shippitSandboxDeployment("production", { production: [name] }, ctx));
  assert.throws(() => shippitSandboxDeployment("preview", {}, ctx));
  for (const candidate of ["/mark8ly/*", name + "/../key", name + "*", name + " ", name.replace("development", "production"), name.replace("test", "live"), name.replace("11111111-1111-4111-8111-111111111111", "not-a-tenant")]) {
    assert.throws(() => shippitSandboxDeployment("development", { development: [candidate] }, ctx));
  }
  assert.throws(() => shippitSandboxDeployment("development", { development: [name, name] }, ctx));
  assert.deepEqual(shippitSandboxDeployment("production", {}, ctx).permissions, []);
});
