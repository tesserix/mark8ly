import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";

// The accept action must send the signed-in uid from the session, never one
// from the client, to the tenant the session is in.

let headerMap = new Map<string, string>();
vi.mock("next/headers", () => ({
  headers: async () => ({ get: (key: string) => headerMap.get(key.toLowerCase()) ?? null }),
}));
vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));

import { acceptTransfer } from "./actions";

let calls: { url: string; method?: string; body: Record<string, unknown> }[] = [];

function install(status: number, body: unknown) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      calls.push({ url: String(input), method: init?.method, body: init?.body ? JSON.parse(init.body as string) : {} });
      return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
    }),
  );
}

describe("acceptTransfer", () => {
  beforeEach(() => {
    calls = [];
    headerMap = new Map([
      ["x-session-tenant-id", "tid-1"],
      ["x-session-user-id", "uid-admin"],
    ]);
  });
  afterEach(() => vi.unstubAllGlobals());

  it("posts the session uid and token to the session tenant", async () => {
    install(200, { data: { accepted: true } });
    expect(await acceptTransfer("tok-1")).toEqual({ ok: true });
    expect(calls).toHaveLength(1);
    expect(calls[0].url).toMatch(/\/internal\/tenants\/tid-1\/ownership-transfer\/accept$/);
    expect(calls[0].method).toBe("POST");
    expect(calls[0].body).toEqual({ uid: "uid-admin", token: "tok-1" });
  });

  it("passes the platform's refusal through", async () => {
    install(403, { error: "transfer_not_for_you", message: "This transfer is for someone else." });
    expect(await acceptTransfer("tok-1")).toEqual({
      ok: false,
      code: "transfer_not_for_you",
      message: "This transfer is for someone else.",
    });
  });

  it("refuses without a session and calls nothing", async () => {
    headerMap = new Map();
    install(200, {});
    const r = await acceptTransfer("tok-1");
    expect(r.ok).toBe(false);
    expect(calls).toHaveLength(0);
  });
});
