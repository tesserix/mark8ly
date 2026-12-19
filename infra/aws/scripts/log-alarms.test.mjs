import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync, readdirSync, statSync } from "node:fs";
import { join } from "node:path";
import { LOG_ALARMS, filterPattern } from "./log-alarms.mjs";

const goRoot = new URL("../../../services/marketplace-api/", import.meta.url).pathname;
const goSource = (() => {
  const out = [];
  const walk = (dir) => {
    for (const name of readdirSync(dir)) {
      const path = join(dir, name);
      if (statSync(path).isDirectory()) walk(path);
      else if (name.endsWith(".go") && !name.endsWith("_test.go")) out.push(readFileSync(path, "utf8"));
    }
  };
  walk(join(goRoot, "cmd"));
  walk(join(goRoot, "internal"));
  return out.join("\n");
})();

// A renamed log line silently turns its alarm off: the filter stops matching and the metric
// reads as "no failures". Pin every message to a string literal the API still logs.
test("every alarm message is still logged by marketplace-api", () => {
  for (const { metric, messages } of LOG_ALARMS) {
    for (const message of messages) {
      const literal = message.endsWith("*") ? `"${message.slice(0, -1)}` : `"${message}"`;
      assert.ok(goSource.includes(literal), `${metric}: no Go log line ${literal}`);
    }
  }
});

test("filter patterns are valid CloudWatch JSON patterns within the size limit", () => {
  assert.equal(filterPattern(["a", "b*"]), '{ ($.msg = "a") || ($.msg = "b*") }');
  for (const { metric, messages } of LOG_ALARMS) {
    const pattern = filterPattern(messages);
    assert.ok(pattern.length <= 1024, `${metric}: pattern is ${pattern.length} characters`);
    for (const message of messages) assert.ok(!message.includes('"'), `${metric}: quote in ${message}`);
  }
});

test("metric names are unique and every alarm has a threshold, period and runbook text", () => {
  assert.equal(new Set(LOG_ALARMS.map((a) => a.metric)).size, LOG_ALARMS.length);
  for (const a of LOG_ALARMS) {
    assert.ok(a.threshold >= 1 && a.period >= 60 && a.description.length > 10, a.metric);
  }
});
