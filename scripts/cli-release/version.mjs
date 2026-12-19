import { readFileSync } from "node:fs";
import { execFileSync } from "node:child_process";
import { pathToFileURL } from "node:url";

const stable = /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/;
const core = (value) => {
  const match = stable.exec(value);
  if (!match) throw new Error("Expected a stable major.minor.patch version");
  return match.slice(1).map(Number);
};
const compare = (a, b) => {
  for (let i = 0; i < 3; i++) if (a[i] !== b[i]) return a[i] - b[i];
  return 0;
};
const baseVersion = (value) => {
  const base = value.replace(/-dev$/, "");
  core(base);
  return base;
};

export function buildVersion(base, revision, channel, productionVersion) {
  base = baseVersion(base);
  if (!/^[a-f0-9]{40}(?:-dirty)?$/.test(revision))
    throw new Error("Expected full source revision");
  if (channel === "development") {
    if (productionVersion)
      throw new Error("Development cannot use a production version");
    return `${base}-dev.g${revision.slice(0, 12)}${revision.endsWith("-dirty") ? "-dirty" : ""}`;
  }
  if (
    channel !== "production" ||
    revision.endsWith("-dirty") ||
    !productionVersion ||
    compare(core(productionVersion), core(base)) < 0
  )
    throw new Error(
      "Production requires an explicit stable version and clean source",
    );
  return productionVersion;
}

// Keep release assets and descriptions out of the child process output buffer.
export function publishedVersions(run = execFileSync) {
  const lines = run(
    "gh",
    [
      "api",
      "repos/tesserix/mark8ly/releases",
      "--paginate",
      "--jq",
      ".[] | select(.prerelease == false and .draft == false) | {tag_name, target_commitish}",
    ],
    { encoding: "utf8" },
  );
  return lines
    .split("\n")
    .filter(Boolean)
    .map((line) => JSON.parse(line));
}

export function nextProductionVersion(base, releases, revision) {
  base = baseVersion(base);
  const published = releases.filter(
    (r) => !r.prerelease && !r.draft && /^v\d+\.\d+\.\d+$/.test(r.tag_name),
  );
  const same = published.find((r) => r.target_commitish === revision);
  if (same) return same.tag_name.slice(1);
  const versions = published
    .map((r) => core(r.tag_name.slice(1)))
    .sort(compare);
  const last = versions.at(-1);
  if (!last || compare(core(base), last) > 0) return base;
  return `${last[0]}.${last[1]}.${last[2] + 1}`;
}

if (
  process.argv[1] &&
  import.meta.url === pathToFileURL(process.argv[1]).href
) {
  const [channel, revision, productionVersion] = process.argv.slice(2);
  const { version } = JSON.parse(
    readFileSync(
      new URL("../../cli/internal/command/protocol.json", import.meta.url),
      "utf8",
    ),
  );
  if (channel === "next-production") {
    if (!/^[a-f0-9]{40}$/.test(revision ?? ""))
      throw new Error("Expected full source revision");
    console.log(nextProductionVersion(version, publishedVersions(), revision));
  } else
    console.log(buildVersion(version, revision, channel, productionVersion));
}
