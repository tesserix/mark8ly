import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("next/headers", () => ({ headers: async () => new Headers({ host: "shop.dev.mark8ly.com" }) }));
vi.mock("@/lib/slug", () => ({ resolveStoreSlug: async () => "shop" }));

import { POST } from "./route";

afterEach(() => vi.unstubAllGlobals());

describe("one-click unsubscribe", () => {
  it("forwards the query token (RFC 8058 POST from a mail provider)", async () => {
    const f = vi.fn().mockResolvedValue(new Response('{"unsubscribed":true}', { status: 200 }));
    vi.stubGlobal("fetch", f);
    const res = await POST(
      new Request("https://shop.dev.mark8ly.com/api/unsubscribe?t=abc", {
        method: "POST",
        headers: { "Content-Type": "application/x-www-form-urlencoded" },
        body: "List-Unsubscribe=One-Click",
      }),
    );
    expect(res.status).toBe(200);
    const [url, init] = f.mock.calls[0]!;
    expect(String(url)).toMatch(/\/storefront\/stores\/shop\/unsubscribe$/);
    expect(JSON.parse(init.body)).toEqual({ token: "abc" });
  });
});
