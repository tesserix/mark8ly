import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

const read = (path) => readFileSync(new URL(path, import.meta.url), "utf8");
test("all web applications use the same Next and React release", () => {
  const lock = JSON.parse(read("../../../package-lock.json")).packages;
  for (const app of ["admin", "storefront", "onboarding"]) {
    const root = "apps/" + app;
    const manifest = JSON.parse(read("../../../" + root + "/package.json"));
    for (const pkg of ["next", "react", "react-dom"]) {
      const version = lock["node_modules/" + pkg].version;
      assert.equal(manifest.dependencies[pkg], version);
      assert.equal(lock[root + "/node_modules/" + pkg]?.version ?? version, version);
    }
    assert.equal(manifest.dependencies.react, manifest.dependencies["react-dom"]);
  }
});

test("web CI, AWS deployment and the web servers run on the selected Node LTS", () => {
  const major = read("../../../.nvmrc").trim().split(".")[0];
  assert.ok(read("../../../.github/workflows/ci.yml").includes('node_version: "' + major + '"'));
  assert.ok(read("../../../.github/workflows/deploy-aws.yml").includes('node-version: "' + major + '"'));
  assert.ok(read("../sst.config.ts").includes('runtime: "nodejs' + major + '.x", architecture: "arm64", layers: [ssmLayer]'));
});

test("SST pins an AWS provider validated for the Node 26 Lambda runtime", () => {
  const version = read("../sst.config.ts").match(/providers:\s*\{[^{}]*aws:\s*\{\s*version:\s*"(\d+)\.(\d+)\.(\d+)"/);
  assert.ok(version, "SST's default AWS 7.20.0 rejects nodejs26.x");
  assert.ok(Number(version[1]) > 7 || (Number(version[1]) === 7 && Number(version[2]) >= 58));
});
