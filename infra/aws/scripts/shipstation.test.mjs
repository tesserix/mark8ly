import test from "node:test";
import assert from "node:assert/strict";
import { stationAccess } from "./shipstation.mjs";

test("the development control plane can create immutable ShipStation credentials", () => {
  const target = { region: "ap-south-1", account: "737498657979" };
  assert.throws(() => stationAccess("production", target));
  assert.throws(() => stationAccess("development", { ...target, account: "wrong" }));
  const config = stationAccess("development", target);
  assert.match(config.resource, /parameter\/mark8ly\/development\/tenants\/\*\/shipping\/\*\/shipstation\/\*\/api-key$/);
  assert.deepEqual(config.reader.Statement[0].Action, ["ssm:GetParameter"]);
  assert.deepEqual(config.writer.Statement[0].Action, ["ssm:PutParameter"]);
  assert.equal(config.writer.Statement[0].Condition.Bool["ssm:Overwrite"], "false");
  assert.equal(config.reader.Statement[0].Resource, config.resource);
  assert.equal(config.writer.Statement[0].Resource, config.resource);
  assert.notEqual(config.writerRole,config.readerRole);
});

test("development uses a compact reader flag within the Lambda budget", () => {
  const { environment } = stationAccess("development", { region: "ap-south-1", account: "737498657979" });
  assert.deepEqual(environment, { SHIP_STAGE: "development" });
  assert.ok(Buffer.byteLength(JSON.stringify(environment)) <= 32);
});

test("Stripe sandbox roles are isolated from shipping and live payment keys", () => {
  const config = stationAccess("development", { region: "ap-south-1", account: "737498657979" });
  const stripe = config.stripe;
  assert.notEqual(stripe.readerRole, config.readerRole);
  assert.notEqual(stripe.writerRole, config.writerRole);
  assert.deepEqual(stripe.reader.Statement[0].Action, ["ssm:GetParameter"]);
  assert.deepEqual(stripe.writer.Statement[0].Action, ["ssm:PutParameter"]);
  assert.equal(stripe.writer.Statement[0].Condition.Bool["ssm:Overwrite"], "false");
  for (const policy of [stripe.reader, stripe.writer]) {
    assert.deepEqual(policy.Statement[0].Resource, ["api_key", "webhook_secret"].map(field =>
      "arn:aws:ssm:ap-south-1:737498657979:parameter/mark8ly/development/tenants/*/payment/*/stripe/test/*/" + field));
  }
});

test("production grants live store credentials only to separate roles", () => {
  const access = stationAccess("production", {account: "838547582458", region: "ap-south-1"});
  assert.equal(access.environment.SHIP_STAGE, "production");
  assert.equal(access.stripe.readerRole, "arn:aws:iam::838547582458:role/mark8ly-production-stripe-live-reader");
  assert.match(access.resource, /838547582458:parameter\/mark8ly\/production\/tenants\//);
  for (const path of access.stripe.writer.Statement[0].Resource) assert.match(path, /\/stripe\/live\//);
  assert.equal(access.stripe.writer.Statement[0].Condition.Bool["ssm:Overwrite"], "false");
  assert.throws(() => stationAccess("production", {account:"838547582458",region:"us-west-2"}));
});

test("partial deployments never read a not-yet-created provisioner URL", async () => {
  const { provisionerEnvironment } = await import("./shipstation.mjs");
  const missing = { get url() { throw new Error("Function URL is not enabled"); } };
  assert.deepEqual(provisionerEnvironment("partial", missing, missing), {});
  assert.throws(() => provisionerEnvironment(undefined, missing), /Function URL/);
  assert.deepEqual(provisionerEnvironment(undefined, { url: "station" }, { url: "shippit" }), {
    SHIPSTATION_PROVISIONER_URL: "station",
    SHIPPIT_PROVISIONER_URL: "shippit",
  });
  assert.deepEqual(provisionerEnvironment(undefined), {});
});

test("Easyship has separate immutable per-stage credential grants", () => {
  for (const [stage, account] of [["development", "737498657979"], ["production", "838547582458"]]) {
    const { easyship } = stationAccess(stage, { region: "ap-south-1", account });
    const read = easyship.reader.Statement[0];
    const write = easyship.writer.Statement[0];
    assert.equal(read.Resource, `arn:aws:ssm:ap-south-1:${account}:parameter/mark8ly/${stage}/tenants/*/shipping/*/easyship/*/api-key`);
    assert.equal(write.Resource, read.Resource);
    assert.deepEqual(read.Action, ["ssm:GetParameter"]);
    assert.deepEqual(write.Action, ["ssm:PutParameter"]);
    assert.equal(write.Condition.Bool["ssm:Overwrite"], "false");
    assert.notEqual(easyship.readerRole, easyship.writerRole);
  }
});
