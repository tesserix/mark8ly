import { beforeEach, describe, expect, it, vi } from "vitest";

const complete = vi.hoisted(() => vi.fn());
const hdrs = vi.hoisted(() => new Map<string, string>());
vi.mock("@/lib/api/settings-api", () => ({ completeSquareConnect: complete }));
vi.mock("next/headers", () => ({ headers: async () => ({ get: (k: string) => hdrs.get(k) ?? null }) }));

import { GET } from "./route";

const state = (payload: object) => Buffer.from(JSON.stringify(payload)).toString("base64url") + ".sig";
const call = (q: string) => GET(new Request(`https://admin.dev.mark8ly.com/payments/square/callback?${q}`));

beforeEach(() => {
  complete.mockReset();
  hdrs.clear();
  hdrs.set("x-session-user-id", "u1");
  hdrs.set("x-session-tenant-id", "t1");
});

describe("Square connect callback", () => {
  it("completes the connection and returns the seller to their store's payments page", async () => {
    complete.mockResolvedValue({ ok: true, data: {} });
    const s = state({ s: "store-1", g: "bondi" });
    const res = await call(`code=sq_1&response_type=code&state=${s}`);
    expect(complete).toHaveBeenCalledWith("store-1", "sq_1", s, { userId: "u1", tenantId: "t1" });
    expect(res.status).toBe(303);
    expect(res.headers.get("location")).toBe("https://bondi-admin.dev.mark8ly.com/settings/payments?square=connected");
  });

  it("passes the API's reason back so the page can say what to fix", async () => {
    complete.mockResolvedValue({ ok: false, error: { code: "location_unusable", message: "x" } });
    const res = await call(`code=sq_1&state=${state({ s: "store-1", g: "bondi" })}`);
    expect(res.headers.get("location")).toBe(
      "https://bondi-admin.dev.mark8ly.com/settings/payments?square=failed&reason=location_unusable",
    );
  });

  it("reports a denial without calling the API", async () => {
    const res = await call(`error=access_denied&state=${state({ s: "store-1", g: "bondi" })}`);
    expect(complete).not.toHaveBeenCalled();
    expect(res.headers.get("location")).toBe("https://bondi-admin.dev.mark8ly.com/settings/payments?square=failed");
  });

  it("refuses an unreadable state or a slug that is not a store slug", async () => {
    expect((await call(`code=sq_1&state=garbage`)).status).toBe(400);
    expect((await call(`code=sq_1&state=${state({ s: "store-1", g: "evil.com/x" })}`)).status).toBe(400);
    expect(complete).not.toHaveBeenCalled();
  });
});
