// @vitest-environment node
import { beforeEach, describe, expect, it, vi } from "vitest";
import { issueCLIGrant, readCLIGrant, handleCLIRead } from "./cli-session";
import operations from "../../../../cli/internal/command/operations.json";
import inputSchemas from "../../../../cli/internal/command/input-schemas.json";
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

it.each([
  ["support_email", "support_email"],
  ["personalisation_field.price_delta", "price_delta"],
  ["private-unknown-field", ""],
])(
  "returns safe validation field %s without upstream messages or credentials",
  async (candidate, expected) => {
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
                field: candidate,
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
      ...(expected ? { field: expected } : {}),
    });
  },
);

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

// Contract forwarding is separate from provider/database business acceptance.
it.each(operations)(
  "dispatches $method $path with pinned identity and consent",
  async (op) => {
    process.env.PLATFORM_INTERNAL_AUTH_SECRET = "synthetic-platform-secret";
    const path = op.path
      .split("/")
      .map((part) =>
        part.startsWith(":") ? `fixture-${part.slice(1)}` : part,
      );
    const schema = inputSchemas as Record<
      string,
      { fields: { name: string; type: string }[] }
    >;
    const fields = "input" in op ? (schema[op.input!]?.fields ?? []) : [];
    let body: Record<string, unknown> = Object.fromEntries(
      fields.map((field) => [field.name, `fixture-${field.name}`]),
    );
    if (op.path === "general")
      body = { name: "Demo", timezone: "UTC", storefront_theme: "split-hero" };
    if (op.path === "products/:id/copy") body.target_store_id = store.id;
    const query = new URLSearchParams();
    if ("query" in op)
      for (const field of schema[op.query!]?.fields ?? [])
        query.append(field.name, "fixture value + &");
    const suffix = query.size ? `?${query}` : "";
    const request = (token: string) => {
      const headers: Record<string, string> = {
        Authorization: `Bearer ${token}`,
        "X-Tenant-Id": "attacker",
      };
      let data: BodyInit | undefined;
      if (op.method !== "GET") {
        if ("transport" in op && op.transport === "multipart") {
          const form = new FormData();
          if (op.path === "csv-imports")
            form.set(
              "file",
              new Blob(["title,sku\nDemo,DEMO\n"]),
              "products.csv",
            );
          else
            for (const field of fields) {
              if (field.type === "file")
                form.set(
                  field.name,
                  new Blob(["synthetic-file"]),
                  "fixture.dat",
                );
              else form.set(field.name, `fixture-${field.name}`);
            }
          data = form;
        } else {
          headers["Content-Type"] = "application/json";
          data = JSON.stringify(body);
        }
      }
      return new Request(
        `https://admin.mark8ly.com/api/cli/stores/${store.id}/${path.join("/")}${suffix}`,
        { method: op.method, headers, body: data },
      );
    };
    const upstream = vi.fn(async (url: string, init: RequestInit) => {
      if (url.endsWith("/stores"))
        return Response.json({ data: [{ ...store, status: "active" }] });
      if (op.path === "general") {
        expect(url).toContain(`/internal/stores/${store.id}`);
        if (op.method !== "GET")
          expect(JSON.parse(init.body as string)).toEqual({
            ...body,
            uid: session.userId,
          });
        return Response.json({
          data: { ...store, tenant_id: session.tenantId },
        });
      }
      expect(url).toContain(
        `/api/v1/admin/stores/${store.id}/${path.join("/")}${suffix}`,
      );
      expect(init.method).toBe(op.method);
      expect(new Headers(init.headers).get("X-Tenant-Id")).toBe(
        session.tenantId,
      );
      expect(new Headers(init.headers).get("Authorization")).toBeNull();
      if (
        op.method !== "GET" &&
        !("transport" in op && op.transport === "multipart")
      )
        expect(JSON.parse(init.body as string)).toEqual(body);
      if ("transport" in op && op.transport === "multipart") {
        const form = await new Response(init.body, {
          headers: init.headers,
        }).formData();
        if (op.path === "csv-imports")
          expect(await (form.get("file") as Blob).text()).toBe(
            "title,sku\nDemo,DEMO\n",
          );
        else
          for (const field of fields) {
            if (field.type === "file")
              expect(await (form.get(field.name) as Blob).text()).toBe(
                "synthetic-file",
              );
            else expect(form.get(field.name)).toBe(`fixture-${field.name}`);
          }
      }
      if ("transport" in op && op.transport === "download")
        return new Response("fixture bytes", {
          headers: { "Content-Type": "text/csv" },
        });
      if ("transport" in op && op.transport === "stream")
        return new Response("data: fixture\n\n", {
          headers: { "Content-Type": "text/event-stream" },
        });
      return Response.json({ id: "fixture" });
    });
    const relative = ["stores", store.id, ...path];
    const writable = issueCLIGrant(
      "synthetic-browser-session",
      session,
      store,
      "https://admin.mark8ly.com",
      true,
      true,
    );
    const response = await handleCLIRead(request(writable), relative, upstream);
    const websocket = "transport" in op && op.transport === "websocket";
    expect(response.status).toBe(websocket ? 406 : 200);
    expect(
      upstream.mock.calls.filter(([url]) => !url.endsWith("/stores")),
    ).toHaveLength(websocket ? 0 : 1);
    if (("scope" in op && op.scope === "manage") || op.method !== "GET") {
      upstream.mockClear();
      expect(
        (await handleCLIRead(request(grant), relative, upstream)).status,
      ).toBe(403);
      expect(
        upstream.mock.calls.filter(([url]) => !url.endsWith("/stores")),
      ).toHaveLength(0);
    }
  },
);

it.each(["unknown", "duplicate", "wrong-type"])(
  "rejects %s multipart credential fields before forwarding",
  async (kind) => {
    const token = issueCLIGrant(
      "synthetic-browser-session",
      session,
      store,
      "https://admin.mark8ly.com",
      true,
      true,
    );
    const form = new FormData();
    form.set("p8", new Blob(["synthetic-key"]), "key.p8");
    form.set("issuer_id", "issuer");
    form.set("key_id", "key");
    if (kind === "unknown") form.set("tenant_id", "attacker");
    if (kind === "duplicate") form.append("key_id", "another");
    if (kind === "wrong-type") form.set("p8", "string instead of file");
    const upstream = vi.fn(async () => Response.json({ data: [store] }));
    const response = await handleCLIRead(
      new Request(
        "https://admin.mark8ly.com/api/cli/stores/store-a/app-credentials/apple",
        {
          method: "POST",
          headers: { Authorization: `Bearer ${token}` },
          body: form,
        },
      ),
      ["stores", store.id, "app-credentials", "apple"],
      upstream,
    );
    expect(response.status).toBe(400);
    expect(upstream).toHaveBeenCalledTimes(1);
  },
);

it("reports development source metadata unless the deployment supplies its channel version", async () => {
  vi.stubEnv("MARK8LY_CLI_VERSION", "1.0.0-dev.gaaaaaaaaaaaa");
  vi.stubEnv("MARK8LY_CLI_CHANNEL", "development");
  try {
    const res = await handleCLIRead(
      new Request("https://admin.mark8ly.com/api/cli/version"),
      ["version"],
    );
    expect(await res.json()).toMatchObject({
      version: "1.0.0-dev.gaaaaaaaaaaaa",
      channel: "development",
      protocol: 1,
    });
  } finally {
    vi.unstubAllEnvs();
  }
});
