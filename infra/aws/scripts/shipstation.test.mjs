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
