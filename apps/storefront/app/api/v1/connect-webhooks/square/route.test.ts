import { afterEach, describe, expect, it, vi } from "vitest";

import { POST } from "./route";

afterEach(() => vi.unstubAllGlobals());

describe("Square Connect webhook forwarder", () => {
  it("passes the raw body and signature to marketplace-api's Square endpoint", async () => {
    const f = vi.fn().mockResolvedValue(new Response('{"status":"ok"}', { status: 200 }));
    vi.stubGlobal("fetch", f);
    const raw = '{"merchant_id":"M1","type":"payment.updated","event_id":"e1"}';
    const res = await POST(
      new Request("https://api.dev.mark8ly.com/api/v1/connect-webhooks/square", {
        method: "POST",
        headers: { "X-Square-HmacSha256-Signature": "c2ln", "Content-Type": "application/json", Cookie: "m8_session=x" },
        body: raw,
      }),
    );
    expect(res.status).toBe(200);
    const [url, init] = f.mock.calls[0]!;
    expect(String(url)).toMatch(/\/api\/v1\/connect-webhooks\/square$/);
    expect(new TextDecoder().decode(init.body)).toBe(raw);
    const h = new Headers(init.headers);
    expect(h.get("x-square-hmacsha256-signature")).toBe("c2ln");
    expect(h.get("cookie")).toBeNull();
  });
});
