import { test } from "node:test";
import assert from "node:assert/strict";
import { buildVersion, nextProductionVersion } from "./version.mjs";
const sha = "a".repeat(40);
test("development versions are source-specific prereleases and reject stable overrides", () => {
  assert.equal(
    buildVersion("1.0.0-dev", sha, "development"),
    "1.0.0-dev.gaaaaaaaaaaaa",
  );
  assert.throws(() => buildVersion("1.0.0-dev", sha, "development", "1.0.0"));
});
test("production requires an explicit stable version and clean source", () => {
  assert.equal(buildVersion("1.0.0-dev", sha, "production", "1.0.1"), "1.0.1");
  for (const version of [undefined, "1.0.0-dev", "01.0.0", "0.9.0"])
    assert.throws(() => buildVersion("1.0.0-dev", sha, "production", version));
  assert.throws(() =>
    buildVersion("1.0.0-dev", sha + "-dirty", "production", "1.0.0"),
  );
});
test("first production starts at 1.0.0, later sources increment patch, retries reuse version", () => {
  assert.equal(nextProductionVersion("1.0.0-dev", [], sha), "1.0.0");
  const releases = [
    {
      tag_name: "v1.0.0",
      target_commitish: "b".repeat(40),
      prerelease: false,
      draft: false,
    },
  ];
  assert.equal(nextProductionVersion("1.0.0-dev", releases, sha), "1.0.1");
  assert.equal(
    nextProductionVersion("1.0.0-dev", releases, "b".repeat(40)),
    "1.0.0",
  );
  assert.equal(nextProductionVersion("1.1.0-dev", releases, sha), "1.1.0");
  assert.equal(
    nextProductionVersion(
      "1.0.0-dev",
      [{ ...releases[0], prerelease: true }],
      sha,
    ),
    "1.0.0",
  );
});

test("production lookup requests compact metadata and handles multiple pages", async () => {
  const { publishedVersions } = await import("./version.mjs");
  const releases = publishedVersions((command, args) => {
    assert.equal(command, "gh");
    assert.ok(args.includes("--paginate"));
    assert.ok(args.includes("--jq"));
    assert.match(args.at(-1), /tag_name, target_commitish/);
    return (
      '{"tag_name":"v1.2.4","target_commitish":"main"}\n' +
      '{"tag_name":"v1.2.3","target_commitish":"' +
      sha +
      '"}\n'
    );
  });
  assert.equal(nextProductionVersion("1.0.0-dev", releases, sha), "1.2.3");
  assert.equal(
    nextProductionVersion(
      "1.0.0-dev",
      publishedVersions(() => ""),
      sha,
    ),
    "1.0.0",
  );
  assert.throws(() => publishedVersions(() => "{broken"));
});
