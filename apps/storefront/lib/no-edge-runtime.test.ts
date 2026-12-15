import { describe, expect, it } from "vitest";
import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";

// The AWS (OpenNext) server bundle has no edge entry point: a route declaring
// runtime = "edge" fails with "Cannot find module .../app-edge-has-no-entrypoint"
// and answers 500. That broke every shop's link-preview image.
function files(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) =>
    e.isDirectory() ? files(path.join(dir, e.name)) : /\.(ts|tsx)$/.test(e.name) ? [path.join(dir, e.name)] : [],
  );
}

describe("storefront routes", () => {
  it("none uses the edge runtime", () => {
    const app = path.resolve(__dirname, "../app");
    const edge = files(app).filter((f) => /export\s+const\s+runtime\s*=\s*["']edge["']/.test(readFileSync(f, "utf8")));
    expect(edge.map((f) => path.relative(app, f))).toEqual([]);
  });
});
