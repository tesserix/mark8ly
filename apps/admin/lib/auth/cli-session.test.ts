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

it("requires explicit configuration consent and forwards an allowed write exactly once", async () => {
  const body = { mode: "own" };
  const request = (token: string) =>
    new Request(
      "https://admin.mark8ly.com/api/cli/stores/store-a/settings/delivery/mode",
      {
        method: "PUT",
        headers: {
          Authorization: `Bearer ${token}`,
          "Content-Type": "application/json",
        },
        body: JSON.stringify(body),
      },
    );
  const upstream = vi.fn(async (url: string, init: RequestInit) => {
    if (url.endsWith("/stores")) return Response.json({ data: [store] });
    expect(init.method).toBe("PUT");
    expect(init.body).toBe(JSON.stringify(body));
    expect(new Headers(init.headers).get("X-User-Id")).toBe(session.userId);
    return Response.json(body);
  });
  expect(
    (
      await handleCLIRead(
        request(grant),
        ["stores", store.id, "settings", "delivery", "mode"],
        upstream,
      )
    ).status,
  ).toBe(403);
  const writable = issueCLIGrant(
    "synthetic-browser-session",
    session,
    store,
    "https://admin.mark8ly.com",
    true,
  );
  const response = await handleCLIRead(
    request(writable),
    ["stores", store.id, "settings", "delivery", "mode"],
    upstream,
  );
  expect(response.status).toBe(200);
  expect(await response.json()).toEqual(body);
  expect(
    upstream.mock.calls.filter(([url]) => !url.endsWith("/stores")),
  ).toHaveLength(1);
});

it("rejects configuration requests with identity overrides, oversized bodies, unsafe operations and revoked membership", async () => {
  const token = issueCLIGrant(
    "synthetic-browser-session",
    session,
    store,
    "https://admin.mark8ly.com",
    true,
  );
  const upstream = vi.fn(async () => Response.json({ data: [store] }));
  const send = (path: string[], body: unknown) =>
    handleCLIRead(
      new Request(
        "https://admin.mark8ly.com/api/cli/stores/store-a/" + path.join("/"),
        {
          method: "PUT",
          headers: {
            Authorization: `Bearer ${token}`,
            "Content-Type": "application/json",
          },
          body: JSON.stringify(body),
        },
      ),
      ["stores", store.id, ...path],
      upstream,
    );
  expect(
    (
      await send(["settings", "delivery", "mode"], {
        mode: "own",
        uid: "attacker",
      })
    ).status,
  ).toBe(400);
  expect(
    (
      await send(["settings", "delivery", "mode"], {
        mode: "x".repeat(1024 * 1024),
      })
    ).status,
  ).toBe(400);
  expect((await send(["orders", "order-a", "refund"], {})).status).toBe(405);
  vi.mocked(fetchSession).mockResolvedValue(null);
  expect(
    (await send(["settings", "delivery", "mode"], { mode: "own" })).status,
  ).toBe(401);
  expect(
    upstream.mock.calls.every(([, init]) => !init || init.method === "GET"),
  ).toBe(true);
});

it("pins general settings to the approved store and derives the platform actor from the verified session", async () => {
  process.env.PLATFORM_INTERNAL_AUTH_SECRET = "synthetic-platform-only";
  const token = issueCLIGrant(
    "synthetic-browser-session",
    session,
    store,
    "https://admin.mark8ly.com",
    true,
  );
  const upstream = vi.fn(async (url: string, init: RequestInit) => {
    if (url.endsWith("/admin/stores")) return Response.json({ data: [store] });
    expect(url).toContain("/internal/stores/store-a");
    expect(JSON.parse(init.body as string)).toEqual({
      name: "Updated demo",
      uid: session.userId,
    });
    return Response.json({
      data: { ...store, name: "Updated demo", tenant_id: session.tenantId },
    });
  });
  const response = await handleCLIRead(
    new Request("https://admin.mark8ly.com/api/cli/stores/store-a/general", {
      method: "PATCH",
      headers: {
        Authorization: `Bearer ${token}`,
        "Content-Type": "application/json",
      },
      body: JSON.stringify({ name: "Updated demo" }),
    }),
    ["stores", store.id, "general"],
    upstream,
  );
  expect(response.status).toBe(200);
  expect(await response.json()).toMatchObject({
    data: { name: "Updated demo" },
  });
});

it("returns safe validation field names without upstream messages or credentials", async () => {
  const token = issueCLIGrant(
    "synthetic-browser-session",
    session,
    store,
    "https://admin.mark8ly.com",
    true,
  );
  const upstream = vi.fn(async (url: string) =>
    url.endsWith("/stores")
      ? Response.json({ data: [store] })
      : Response.json(
          {
            error: "validation_failed",
            message: "upstream-private-payload",
            details: {
              field: "support_email",
              value: "upstream-private-value",
            },
          },
          { status: 400 },
        ),
  );
  const response = await handleCLIRead(
    new Request("https://admin.mark8ly.com/api/cli/stores/store-a/branding", {
      method: "PUT",
      headers: {
        Authorization: `Bearer ${token}`,
        "Content-Type": "application/json",
      },
      body: JSON.stringify({ support_email: "demo@example.test" }),
    }),
    ["stores", store.id, "branding"],
    upstream,
  );
  expect(response.status).toBe(400);
  expect(await response.json()).toEqual({
    error: "invalid_parameters",
    field: "support_email",
  });
});

it("keeps management commands separate from configuration grants and preserves authorized downloads", async () => {
  const configure = issueCLIGrant(
    "synthetic-browser-session",
    session,
    store,
    "https://admin.mark8ly.com",
    true,
  );
  const manage = issueCLIGrant(
    "synthetic-browser-session",
    session,
    store,
    "https://admin.mark8ly.com",
    false,
    true,
  );
  const upstream = vi.fn(async (url: string, init: RequestInit) => {
    if (url.endsWith("/stores")) return Response.json({ data: [store] });
    if (init.method === "DELETE") return new Response(null, { status: 204 });
    return new Response("sku,title\nDEMO,Demo product\n", {
      headers: { "Content-Type": "text/csv", "Set-Cookie": "must-not-leak=1" },
    });
  });
  const remove = (token: string) =>
    handleCLIRead(
      new Request(
        "https://admin.mark8ly.com/api/cli/stores/store-a/products/product-a",
        {
          method: "DELETE",
          headers: {
            Authorization: `Bearer ${token}`,
            "Content-Type": "application/json",
          },
          body: "{}",
        },
      ),
      ["stores", store.id, "products", "product-a"],
      upstream,
    );
  expect((await remove(configure)).status).toBe(403);
  expect((await remove(manage)).status).toBe(200);
  const response = await handleCLIRead(
    new Request(
      "https://admin.mark8ly.com/api/cli/stores/store-a/products/export.csv",
      { headers: { Authorization: `Bearer ${grant}` } },
    ),
    ["stores", store.id, "products", "export.csv"],
    upstream,
  );
  expect(response.headers.get("Content-Type")).toContain("text/csv");
  expect(response.headers.has("Set-Cookie")).toBe(false);
  expect(await response.text()).toContain("DEMO,Demo product");
});

it("does not treat a billing completion GET as a read grant", async () => {
  const upstream = vi.fn(async () => Response.json({ data: [store] }));
  const response = await handleCLIRead(
    new Request(
      "https://admin.mark8ly.com/api/cli/stores/store-a/subscription/complete-action",
      { headers: { Authorization: `Bearer ${grant}` } },
    ),
    ["stores", store.id, "subscription", "complete-action"],
    upstream,
  );
  expect(response.status).toBe(403);
  expect(upstream.mock.calls).toHaveLength(1);
});

it("only permits an explicitly named copy target among the current authorized active stores", async () => {
  const token = issueCLIGrant(
    "synthetic-browser-session",
    session,
    store,
    "https://admin.mark8ly.com",
    false,
    true,
  );
  const upstream = vi.fn(async (url: string) =>
    url.endsWith("/stores")
      ? Response.json({
          data: [
            { ...store, status: "active" },
            {
              id: "target-store",
              name: "Target",
              slug: "target",
              status: "active",
            },
          ],
        })
      : Response.json({ id: "copied-product" }, { status: 201 }),
  );
  const copy = (target: string) =>
    handleCLIRead(
      new Request(
        "https://admin.mark8ly.com/api/cli/stores/store-a/products/product-a/copy",
        {
          method: "POST",
          headers: {
            Authorization: `Bearer ${token}`,
            "Content-Type": "application/json",
          },
          body: JSON.stringify({ target_store_id: target }),
        },
      ),
      ["stores", store.id, "products", "product-a", "copy"],
      upstream,
    );
  expect((await copy("target-store")).status).toBe(201);
  expect((await copy("foreign-store")).status).toBe(404);
  expect(
    upstream.mock.calls.filter(([url]) => !url.endsWith("/stores")),
  ).toHaveLength(1);
});
