import { afterEach, describe, expect, it, vi } from "vitest";

import { getProductByHandle } from "./marketplace-api";

afterEach(() => vi.unstubAllGlobals());

describe("getProductByHandle", () => {
  // Next's data cache keeps only 200s, so a cached product outlives its deletion.
  it("reads the product fresh, never from the data cache", async () => {
    const f = vi.fn().mockResolvedValue(new Response(JSON.stringify({ handle: "tee" }), { status: 200 }));
    vi.stubGlobal("fetch", f);
    expect(await getProductByHandle("bondi", "tee")).toEqual({ handle: "tee" });
    expect(f.mock.calls[0]![1]).toMatchObject({ cache: "no-store" });
    expect(f.mock.calls[0]![1]).not.toHaveProperty("next");
  });
});
