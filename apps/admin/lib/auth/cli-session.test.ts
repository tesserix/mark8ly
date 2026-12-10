// @vitest-environment node
import { beforeEach, describe, expect, it, vi } from "vitest";
import { issueCLIGrant, readCLIGrant, handleCLIRead } from "./cli-session";
import { fetchSession } from "./session";
vi.mock("./session", () => ({ fetchSession: vi.fn() }));
const session = {
  userId: "user-a",
  tenantId: "tenant-a",
  email: "owner@example.test",
};
const store = { id: "store-a", name: "Wear your art", slug: "wear-your-art" };
let grant: string;
beforeEach(() => {
  process.env.SESSION_ENCRYPT_KEY = "12345678901234567890123456789012";
  process.env.MARKETPLACE_INTERNAL_AUTH_SECRET = "test-internal-only";
  vi.mocked(fetchSession).mockResolvedValue(session);
  grant = issueCLIGrant(
    "synthetic-browser-session",
    session,
    store,
    "https://admin.mark8ly.com",
  );
});
describe("store-bound CLI sessions", () => {
  it("seals the browser credential and rejects tampering, expiry and the wrong audience", () => {
    expect(grant).not.toContain("synthetic-browser-session");
    expect(readCLIGrant(grant, "https://admin.mark8ly.com").store.id).toBe(
      store.id,
    );
    expect(() =>
      readCLIGrant(grant + "x", "https://admin.mark8ly.com"),
    ).toThrow();
    expect(() =>
      readCLIGrant(grant, "https://admin.dev.mark8ly.com"),
    ).toThrow();
    expect(() =>
      readCLIGrant(grant, "https://admin.mark8ly.com", Date.now() + 3600001),
    ).toThrow();
  });
  it("returns no context without a valid CLI grant, even with browser cookies or spoofed identity", async () => {
    const request = new Request("https://admin.mark8ly.com/api/cli/context", {
      headers: { Cookie: "m8_session=anything", "X-User-Id": "owner" },
    });
    expect((await handleCLIRead(request, ["context"])).status).toBe(401);
  });
  it("revalidates browser identity and current membership, forwarding only verified headers", async () => {
    const upstream = vi.fn(async (url: string, init: RequestInit) => {
      expect(init.headers).toMatchObject({
        "X-User-Id": "user-a",
        "X-Tenant-Id": "tenant-a",
        "X-Internal-Auth": "test-internal-only",
      });
      expect(new Headers(init.headers).has("Authorization")).toBe(false);
      return Response.json(
        url.endsWith("/stores")
          ? { data: [store] }
          : { data: [{ id: "product-a" }] },
      );
    });
    const request = new Request(
      "https://admin.mark8ly.com/api/cli/stores/store-a/products?limit=2",
      {
        headers: {
          Authorization: `Bearer ${grant}`,
          "X-Tenant-Id": "attacker",
        },
      },
    );
    const res = await handleCLIRead(
      request,
      ["stores", "store-a", "products"],
      upstream,
    );
    expect(res.status).toBe(200);
    expect(await res.json()).toEqual({ data: [{ id: "product-a" }] });
    expect(upstream.mock.calls[1]?.[0]).toContain(
      "/api/v1/admin/stores/store-a/products?limit=2",
    );
    vi.mocked(fetchSession).mockResolvedValue(null);
    expect((await handleCLIRead(request, ["context"], upstream)).status).toBe(
      401,
    );
    vi.mocked(fetchSession).mockResolvedValue({
      ...session,
      tenantId: "other",
    });
    expect((await handleCLIRead(request, ["context"], upstream)).status).toBe(
      401,
    );
  });
  it("refuses foreign stores, revoked membership, identity query overrides, writes and upstream redirects", async () => {
    const request = (suffix = "") =>
      new Request(`https://admin.mark8ly.com/api/cli/context${suffix}`, {
        headers: { Authorization: `Bearer ${grant}` },
      });
    const stores = vi.fn(async () => Response.json({ data: [store] }));
    expect(
      (await handleCLIRead(request(), ["stores", "other", "products"], stores))
        .status,
    ).toBe(403);
    expect(
      (await handleCLIRead(request("?tenant_id=other"), ["context"], stores))
        .status,
    ).toBe(400);
    expect(
      (
        await handleCLIRead(
          new Request(request(), { method: "POST" }),
          ["context"],
          stores,
        )
      ).status,
    ).toBe(405);
    expect(
      (
        await handleCLIRead(request(), ["context"], async () =>
          Response.json({ data: [] }),
        )
      ).status,
    ).toBe(403);
    expect(
      (
        await handleCLIRead(
          request(),
          ["context"],
          async () =>
            new Response(null, {
              status: 302,
              headers: { Location: "https://attacker.example" },
            }),
        )
      ).status,
    ).toBe(502);
  });
});
