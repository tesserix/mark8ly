import { afterEach, describe, expect, it, vi } from "vitest";

import { POST } from "./route";

afterEach(() => vi.unstubAllGlobals());

const params = (storeSlug: string, provider: string) => ({ params: Promise.resolve({ storeSlug, provider }) });

describe("payment webhook forwarder", () => {
  it("passes the raw body and signature to marketplace-api and returns its answer", async () => {
    const f = vi.fn().mockResolvedValue(new Response('{"received":true}', { status: 200 }));
    vi.stubGlobal("fetch", f);
    const raw = '{"id":"evt_1","type":"checkout.session.completed"}';
    const res = await POST(
      new Request("https://api.dev.mark8ly.com/api/v1/webhooks/the-bondi-store/stripe", {
        method: "POST",
        headers: { "Stripe-Signature": "t=1,v1=abc", "Content-Type": "application/json", Cookie: "m8_session=x" },
        body: raw,
      }),
      params("the-bondi-store", "stripe"),
    );
    expect(res.status).toBe(200);
    const [url, init] = f.mock.calls[0]!;
    expect(String(url)).toMatch(/\/api\/v1\/webhooks\/the-bondi-store\/stripe$/);
    expect(new TextDecoder().decode(init.body)).toBe(raw);
    const h = new Headers(init.headers);
    expect(h.get("stripe-signature")).toBe("t=1,v1=abc");
    expect(h.get("cookie")).toBeNull();
  });

  it("cannot be steered off the webhook path", async () => {
    const f = vi.fn().mockResolvedValue(new Response(null, { status: 200 }));
    vi.stubGlobal("fetch", f);
    await POST(new Request("https://x/", { method: "POST", body: "{}" }), params("../../internal", "x?y=1"));
    expect(String(f.mock.calls[0]![0])).toMatch(/\/api\/v1\/webhooks\/\.\.%2F\.\.%2Finternal\/x%3Fy%3D1$/);
  });

  it("answers 502 when marketplace-api is unreachable, so the provider retries", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("down")));
    const res = await POST(new Request("https://x/", { method: "POST", body: "{}" }), params("s", "stripe"));
    expect(res.status).toBe(502);
  });
});
