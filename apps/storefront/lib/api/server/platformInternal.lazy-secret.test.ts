import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { afterEach, describe, expect, it, vi } from "vitest";

// On AWS the secret is copied from SSM into process.env by ensureAwsRuntime()
// AFTER this module has been imported, so it must be read at call time.
afterEach(() => {
  delete process.env.PLATFORM_INTERNAL_AUTH_SECRET;
  vi.resetModules();
  vi.unstubAllGlobals();
});

describe("platform internal auth secret", () => {
  it("is read at call time, not at import", async () => {
    delete process.env.PLATFORM_INTERNAL_AUTH_SECRET;
    vi.resetModules();
    const mod = await import("./platformInternal");
    process.env.PLATFORM_INTERNAL_AUTH_SECRET = "late-secret\n";

    expect(mod.platformInternalHeaders()).toEqual({
      "X-Internal-Auth": "late-secret",
    });

    const fetchMock = vi.fn().mockResolvedValue(new Response(null));
    vi.stubGlobal("fetch", fetchMock);
    await mod.platformInternalFetch("/internal/x");
    const headers = (fetchMock.mock.calls[0]![1] as RequestInit).headers as Headers;
    expect(headers.get("X-Internal-Auth")).toBe("late-secret");
  });

  it("omits the header when the secret is unset", async () => {
    const mod = await import("./platformInternal");
    expect(mod.platformInternalHeaders()).toEqual({});
  });
});

// Guard: no module may capture an SSM-delivered secret in a module-level
// constant (the bug this file was written for).
const SSM_SECRETS =
  /^(?:export\s+)?const\s+\w+\s*=\s*\(?\s*process\.env\.(?:MARKETPLACE_INTERNAL_AUTH_SECRET|PLATFORM_INTERNAL_AUTH_SECRET|SESSION_ENCRYPT_KEY|MARKETPLACE_STOREFRONT_KEY)\b/m;

function sources(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    if (["node_modules", ".next", "tests"].includes(e.name)) return [];
    const p = path.join(dir, e.name);
    if (e.isDirectory()) return sources(p);
    return /\.tsx?$/.test(e.name) && !/\.test\.tsx?$/.test(e.name) ? [p] : [];
  });
}

describe("SSM secrets", () => {
  it("are never captured at module scope", () => {
    const root = path.resolve(__dirname, "../../..");
    const offenders = sources(root).filter((f) =>
      SSM_SECRETS.test(readFileSync(f, "utf8").replace(/\n[ \t]+/g, " ")),
    );
    expect(offenders.map((f) => path.relative(root, f))).toEqual([]);
  });
});
