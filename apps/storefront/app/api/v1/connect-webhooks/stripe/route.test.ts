import { afterEach, describe, expect, it, vi } from "vitest";

import { POST } from "./route";

afterEach(() => vi.unstubAllGlobals());

describe("Stripe Connect webhook forwarder", () => {
  it("passes the raw body and signature to marketplace-api's Connect endpoint", async () => {
    const f = vi.fn().mockResolvedValue(new Response('{"status":"ok"}', { status: 200 }));
    vi.stubGlobal("fetch", f);
    const raw = '{"id":"evt_1","type":"payment_intent.succeeded","account":"acct_1"}';
    const res = await POST(
      new Request("https://api.dev.mark8ly.com/api/v1/connect-webhooks/stripe", {
        method: "POST",
        headers: { "Stripe-Signature": "t=1,v1=abc", "Content-Type": "application/json", Cookie: "m8_session=x" },
        body: raw,
      }),
    );
    expect(res.status).toBe(200);
    const [url, init] = f.mock.calls[0]!;
    expect(String(url)).toMatch(/\/api\/v1\/connect-webhooks\/stripe$/);
    expect(new TextDecoder().decode(init.body)).toBe(raw);
    const h = new Headers(init.headers);
    expect(h.get("stripe-signature")).toBe("t=1,v1=abc");
    expect(h.get("cookie")).toBeNull();
  });
});
