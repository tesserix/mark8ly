import { beforeEach, describe, expect, it, vi } from "vitest";

// Payments, shipping and warehouse writes are owner-or-admin in
// marketplace-api (routes.go); the server actions must refuse staff before
// calling it.
const headerMap = new Map<string, string>();
vi.mock("next/headers", () => ({
  headers: async () => ({ get: (k: string) => headerMap.get(k.toLowerCase()) ?? null }),
  cookies: async () => ({ get: () => undefined, set: vi.fn() }),
}));
vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
const fetchMock = vi.fn();
vi.stubGlobal("fetch", fetchMock);

import { removePaymentConfig } from "./payments/actions";

beforeEach(() => {
  fetchMock.mockReset();
  headerMap.clear();
  headerMap.set("x-session-user-id", "u1");
  headerMap.set("x-session-tenant-id", "t1");
  headerMap.set("x-session-store-id", "s1");
});

describe("owner-or-admin settings actions", () => {
  it("refuses staff without calling marketplace-api", async () => {
    headerMap.set("x-session-role", "staff");
    const r = await removePaymentConfig("stripe" as never);
    expect(JSON.stringify(r)).toMatch(/false|error|denied|permission/i);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("lets an admin through to marketplace-api", async () => {
    headerMap.set("x-session-role", "admin");
    fetchMock.mockResolvedValue(new Response(JSON.stringify({ data: { deleted: true } }), { status: 200, headers: { "content-type": "application/json" } }));
    await removePaymentConfig("stripe" as never);
    expect(fetchMock).toHaveBeenCalled();
  });
});
