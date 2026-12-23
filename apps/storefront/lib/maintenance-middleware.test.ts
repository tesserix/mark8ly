import { afterEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";

// The storefront middleware during maintenance (#1576): which requests get the
// back-soon page and which pass through.
const closed = { active: true, surfaces: ["storefront"], message: null, ends_at: null };

async function run(method: string, path: string, state: unknown = closed): Promise<Response> {
  vi.resetModules(); // the middleware caches the state for 30 s per module
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) =>
      url.endsWith("/api/v1/maintenance")
        ? Response.json(state)
        : Response.json({ slug: "shop", custom_domain: "" }),
    ),
  );
  const { middleware } = await import("../middleware");
  const req = new NextRequest(`https://shop.mark8ly.com${path}`, {
    method,
    headers: { host: "shop.mark8ly.com", origin: "https://shop.mark8ly.com" },
  });
  return middleware(req);
}

const isBackSoon = (r: Response) => r.status === 503 && r.headers.get("x-mark8ly-maintenance") === "1";

describe("storefront middleware in maintenance", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("serves the back-soon page to page loads", async () => {
    for (const path of ["/", "/products/mug", "/checkout", "/cart"]) {
      expect(isBackSoon(await run("GET", path)), path).toBe(true);
    }
    expect(isBackSoon(await run("HEAD", "/"))).toBe(true);
  });

  it("passes /api, POST, order pages and route handlers through", async () => {
    const through: Array<[string, string]> = [
      ["GET", "/api/checkout/ordering-status"],
      ["POST", "/checkout"],
      ["GET", "/orders/0f8e2b7a-1111-4222-8333-444455556666"],
      ["GET", "/orders/0f8e2b7a-1111-4222-8333-444455556666?payment=success"],
      ["GET", "/auth/google/finish"],
      ["GET", "/sign-out"],
      ["GET", "/media/product/abc/1"],
      ["GET", "/llms.txt"],
      ["GET", "/ai.txt"],
    ];
    for (const [method, path] of through) {
      expect(isBackSoon(await run(method, path)), `${method} ${path}`).toBe(false);
    }
  });

  it("passes everything through when the storefront is open or the check fails", async () => {
    expect(isBackSoon(await run("GET", "/", { active: true, surfaces: ["admin"] }))).toBe(false);
    expect(isBackSoon(await run("GET", "/", { active: false, surfaces: [] }))).toBe(false);
    expect(isBackSoon(await run("GET", "/", "garbage"))).toBe(false);
  });
});
