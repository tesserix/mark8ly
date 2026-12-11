import { afterEach, describe, expect, it, vi } from "vitest";

import { forwardMobileApi } from "./forward-mobile";

afterEach(() => vi.unstubAllGlobals());

const BASE = "https://admin-fn.lambda-url.ap-south-1.on.aws/";

describe("forwardMobileApi", () => {
  it("moves the bearer out of Authorization and keeps path, query and body", async () => {
    const f = vi.fn().mockResolvedValue(new Response('{"data":{}}', { status: 200, headers: { "content-type": "application/json" } }));
    vi.stubGlobal("fetch", f);
    const res = await forwardMobileApi(
      new Request("https://api.dev.mark8ly.com/api/v1/mobile/admin/stores/s1/orders?page=2", {
        method: "POST",
        headers: { Authorization: "Bearer abc", "Content-Type": "application/json", Cookie: "m8_session=x", "X-Forwarded-For": "1.2.3.4" },
        body: '{"a":1}',
      }),
      BASE,
      ["admin", "stores", "s1", "orders"],
    );
    expect(res.status).toBe(200);
    const [url, init] = f.mock.calls[0]!;
    expect(String(url)).toBe("https://admin-fn.lambda-url.ap-south-1.on.aws/api/v1/mobile/admin/stores/s1/orders?page=2");
    const h = new Headers(init.headers);
    expect(h.get("authorization")).toBeNull();
    expect(h.get("x-mobile-authorization")).toBe("Bearer abc");
    expect(h.get("cookie")).toBeNull();
    expect(h.get("x-forwarded-for")).toBe("1.2.3.4");
    expect(new TextDecoder().decode(init.body)).toBe('{"a":1}');
  });

  it("refuses dot segments that would leave the mobile prefix", async () => {
    const f = vi.fn();
    vi.stubGlobal("fetch", f);
    const res = await forwardMobileApi(new Request("https://x/"), BASE, ["..", "internal", "x"]);
    expect(res.status).toBe(404);
    expect(f).not.toHaveBeenCalled();
  });

  it("encodes each segment so one cannot carry a slash or a query", async () => {
    const f = vi.fn().mockResolvedValue(new Response(null, { status: 204 }));
    vi.stubGlobal("fetch", f);
    await forwardMobileApi(new Request("https://x/"), BASE, ["admin", "a/b?c=1"]);
    expect(String(f.mock.calls[0]![0])).toMatch(/\/api\/v1\/mobile\/admin\/a%2Fb%3Fc%3D1$/);
  });

  it("answers 502 when the API is unreachable", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("down")));
    const res = await forwardMobileApi(new Request("https://x/"), BASE, ["admin", "stores"]);
    expect(res.status).toBe(502);
  });
});
