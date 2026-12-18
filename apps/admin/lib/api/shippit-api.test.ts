import { afterEach, describe, it, expect, vi } from "vitest";
import { submitShippitConnection } from "./shippit-api";
afterEach(() => {
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
});
describe("secure Shippit key submission", () => {
  it("refuses a plaintext upstream before calling fetch", async () => {
    vi.stubEnv("MARKETPLACE_API_URL", "http://localhost:8087");
    const fetch = vi.fn();
    vi.stubGlobal("fetch", fetch);
    const result = await submitShippitConnection(
      "store",
      { warehouse_id: "warehouse", api_key: "synthetic-private-key" },
      { userId: "owner", tenantId: "tenant" },
    );
    expect(result.ok).toBe(false);
    expect(fetch).not.toHaveBeenCalled();
  });
  it("never returns a credential echoed in an upstream error", async () => {
    vi.stubEnv("MARKETPLACE_API_URL", "https://api.dev.mark8ly.com");
    const fetch = vi
      .fn()
      .mockResolvedValue(
        new Response("synthetic-private-key", { status: 502 }),
      );
    vi.stubGlobal("fetch", fetch);
    const result = await submitShippitConnection(
      "store",
      { warehouse_id: "warehouse", api_key: "synthetic-private-key" },
      { userId: "owner", tenantId: "tenant" },
    );
    expect(JSON.stringify(result)).not.toContain("synthetic-private-key");
    const [, options] = fetch.mock.calls[0]!;
    expect(options.redirect).toBe("error");
    expect(options.cache).toBe("no-store");
  });
});

it("explains the separate store requirement without echoing ownership details", async () => {
  vi.stubEnv("MARKETPLACE_API_URL", "https://api.dev.mark8ly.com");
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(new Response("private details", { status: 409 })),
  );
  const result = await submitShippitConnection(
    "store",
    { warehouse_id: "warehouse", api_key: "synthetic" },
    { userId: "owner", tenantId: "tenant" },
  );
  expect(result.ok).toBe(false);
  if (!result.ok) expect(result.message).toContain("dedicated Shippit account");
  expect(JSON.stringify(result)).not.toContain("private details");
});
