import assert from "node:assert/strict";
import { test } from "node:test";
import { summarize } from "./postgres-diff-summary.mjs";

const root = "urn:pulumi:development::mark8ly::sst:aws:Postgres::Db";
const child = "urn:pulumi:development::mark8ly::sst:aws:Postgres$";
const instance = `${child}aws:rds/instance:Instance::DbInstance`;
const group = "urn:pulumi:development::mark8ly::aws:ec2/securityGroup:SecurityGroup::Db";

test("accepts read-only database references without printing private fields", () => {
  const result = summarize(JSON.stringify([{urn: instance, op: "read", new: {inputs: {password: "private-sentinel"}}}, {urn: group, op: "read"}]));
  assert.deepEqual(result, {resources: [{name: "DbInstance", operation: "read"}, {name: "Db", operation: "read"}], unsafe: false});
  assert.ok(!JSON.stringify(result).includes("private-sentinel"));
});

test("blocks physical creation, update, deletion or replacement", () => {
  for (const op of ["create", "update", "delete", "replace", "create-replacement", "delete-replaced", "import"]) {
    assert.equal(summarize(JSON.stringify([{urn: instance, op}])).unsafe, true);
  }
});

test("allows logical component changes and state-only discards", () => {
  assert.equal(summarize(JSON.stringify([{urn: root, op: "create"}, {urn: instance, op: "discard"}])).unsafe, false);
});

test("includes every database component child, including unexpected new children", () => {
  assert.equal(summarize(JSON.stringify([{urn: `${child}aws:secretsmanager/secret:Secret::DbNewSecret`, op: "create"}])).unsafe, true);
});

test("ignores unrelated app changes and accepts an empty diff", () => {
  assert.deepEqual(summarize('[]'), {resources: [], unsafe: false});
  assert.deepEqual(summarize(JSON.stringify([{urn: "urn:pulumi:development::mark8ly::aws:lambda/function:Function::Api", op: "update"}])), {resources: [], unsafe: false});
});

test("rejects malformed metadata and unknown database operations", () => {
  for (const body of ['private-sentinel', '{}', '[null]', '[{}]', JSON.stringify([{urn: instance, op: {secret: "private-sentinel"}}]), JSON.stringify([{urn: instance, op: "unknown-private-sentinel"}])]) {
    assert.throws(() => summarize(body));
  }
});


test("component-version metadata does not own physical database resources", () => {
  const urn = "urn:pulumi:development::mark8ly::sst:aws:Postgres$sst:sst:Version::DbVersion";
  assert.equal(summarize(JSON.stringify([{ urn, op: "create" }, { urn: instance, op: "read" }])).unsafe, false);
});

test("production uses its own stage and blocks creating a database", () => {
  const prod = "urn:pulumi:production::mark8ly::sst:aws:Postgres$aws:rds/instance:Instance::DbInstance";
  assert.deepEqual(summarize(JSON.stringify([{urn: prod, op: "create"}]), "production"), {resources: [{name: "DbInstance", operation: "create"}], unsafe: true});
  assert.deepEqual(summarize(JSON.stringify([{urn: prod, op: "read"}]), "production"), {resources: [{name: "DbInstance", operation: "read"}], unsafe: false});
  // A development urn is not a production database resource.
  assert.deepEqual(summarize(JSON.stringify([{urn: prod.replace("production", "development"), op: "create"}]), "production"), {resources: [], unsafe: false});
  assert.throws(() => summarize("[]", "staging"));
});
