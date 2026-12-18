import test from "node:test";
import assert from "node:assert/strict";
import { stationAccess } from "./shipstation.mjs";

test("only the development control plane can create immutable ShipStation credentials", () => {
  const target = { region: "ap-south-1", account: "737498657979" };
  assert.equal(stationAccess("production", target), undefined);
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
  assert.deepEqual(environment, { SHIPSTATION_DEV: "true" });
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
