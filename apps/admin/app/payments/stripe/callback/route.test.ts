import { beforeEach, describe, expect, it, vi } from "vitest";

const complete = vi.hoisted(() => vi.fn());
const hdrs = vi.hoisted(() => new Map<string, string>());
vi.mock("@/lib/api/settings-api", () => ({ completeStripeConnect: complete }));
vi.mock("next/headers", () => ({ headers: async () => ({ get: (k: string) => hdrs.get(k) ?? null }) }));

import { GET } from "./route";

// The state is base64url JSON + "." + signature; the route reads the store
// and slug only to route, the API verifies the signature.
const state = (payload: object) => Buffer.from(JSON.stringify(payload)).toString("base64url") + ".sig";
const call = (q: string) => GET(new Request(`https://admin.dev.mark8ly.com/payments/stripe/callback?${q}`));

beforeEach(() => {
  complete.mockReset();
  hdrs.clear();
  hdrs.set("x-session-user-id", "u1");
  hdrs.set("x-session-tenant-id", "t1");
});

describe("Stripe Connect callback", () => {
  it("completes the connection and returns the seller to their store's payments page", async () => {
    complete.mockResolvedValue({ ok: true, data: {} });
    const s = state({ s: "store-1", t: "t1", u: "u1", g: "bondi", e: 9e9 });
    const res = await call(`code=ac_1&state=${s}`);
    expect(complete).toHaveBeenCalledWith("store-1", "ac_1", s, { userId: "u1", tenantId: "t1" });
    expect(res.status).toBe(303);
    expect(res.headers.get("location")).toBe("https://bondi-admin.dev.mark8ly.com/settings/payments?stripe=connected");
  });

  it("reports a refusal or a failed exchange as failed", async () => {
    const s = state({ s: "store-1", g: "bondi" });
    let res = await call(`error=access_denied&state=${s}`);
    expect(complete).not.toHaveBeenCalled();
    expect(res.headers.get("location")).toBe("https://bondi-admin.dev.mark8ly.com/settings/payments?stripe=failed");

    complete.mockResolvedValue({ ok: false, error: { code: "connect_failed", message: "x" } });
    res = await call(`code=ac_1&state=${s}`);
    expect(res.headers.get("location")).toBe("https://bondi-admin.dev.mark8ly.com/settings/payments?stripe=failed");
  });

  it("refuses a state it cannot read, without calling the API", async () => {
    const res = await call(`code=ac_1&state=garbage`);
    expect(res.status).toBe(400);
    expect(complete).not.toHaveBeenCalled();
  });

  it("refuses a slug that is not a plain store slug", async () => {
    const res = await call(`code=ac_1&state=${state({ s: "store-1", g: "evil.com/x" })}`);
    expect(res.status).toBe(400);
  });
});
