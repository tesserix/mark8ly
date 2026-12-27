import { afterEach, describe, expect, it, vi } from "vitest";

import { fetchAssistedStatus } from "./marketplace-api";

afterEach(() => vi.unstubAllGlobals());

describe("fetchAssistedStatus", () => {
  it("reads the status and AI switch from the data envelope", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({ data: { status: "draft", ai_enabled: true } }), { status: 200 })));
    expect(await fetchAssistedStatus("s1", { userId: "u", tenantId: "t" })).toEqual({ status: "draft", aiEnabled: true });
  });
  it("is null when the API refuses", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => new Response("{}", { status: 403 })));
    expect(await fetchAssistedStatus("s1", { userId: "u", tenantId: "t" })).toBeNull();
  });
});
