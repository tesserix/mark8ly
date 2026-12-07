import { afterEach, describe, expect, it, vi } from "vitest";

import { POST } from "./route";

afterEach(() => vi.unstubAllGlobals());

describe("resend webhook forwarder", () => {
  it("forwards the raw body and svix headers to marketplace-api", async () => {
    const f = vi.fn().mockResolvedValue(new Response("{}", { status: 200 }));
    vi.stubGlobal("fetch", f);
    const raw = '{"type":"email.delivered","data":{"email_id":"e1"}}';
    const res = await POST(
      new Request("https://admin.dev.mark8ly.com/webhooks/resend", {
        method: "POST",
        headers: { "svix-id": "msg_1", "svix-timestamp": "1", "svix-signature": "v1,abc", Cookie: "x=1" },
        body: raw,
      }),
    );
    expect(res.status).toBe(200);
    const [url, init] = f.mock.calls[0]!;
    expect(String(url)).toMatch(/\/webhooks\/resend$/);
    expect(new TextDecoder().decode(init.body)).toBe(raw);
    const h = new Headers(init.headers);
    expect(h.get("svix-signature")).toBe("v1,abc");
    expect(h.get("cookie")).toBeNull();
  });
});
