import { describe, expect, it, vi } from "vitest";
import { authorizeCLIForSession } from "./cli-access";

const request = {
  callback: "http://127.0.0.1:54321/callback",
  state: "s".repeat(43),
  key: "k".repeat(392),
  admin: "https://wear-your-art-admin.mark8ly.com",
};
const session = {
  userId: "user-a",
  tenantId: "tenant-a",
  email: "synthetic@example.test",
};
const identity = { user_id: "user-a", tenant_id: "tenant-a" };
const store = { id: "store-a", name: "Wear Your Art", slug: "wear-your-art" };

function transport(who = identity, stores = [store]) {
  return vi.fn(async (url: string, init: RequestInit) => {
    expect(init.headers).toMatchObject({
      Authorization: "Bearer synthetic-token",
    });
    expect(init.cache).toBe("no-store");
    return Response.json({ data: url.endsWith("/context") ? who : stores });
  });
}

describe("CLI browser authorization", () => {
  it("requires a completed browser session before making any API request", async () => {
    const fetcher = transport();
    await expect(
      authorizeCLIForSession(
        request,
        "synthetic-token",
        null,
        "http://api.test",
        fetcher,
      ),
    ).rejects.toThrow();
    expect(fetcher).not.toHaveBeenCalled();
  });
  it("matches verified token identity/tenant to the session and authorizes the requested store", async () => {
    await expect(
      authorizeCLIForSession(
        request,
        "synthetic-token",
        session,
        "http://api.test",
        transport(),
      ),
    ).resolves.toEqual(store);
    for (const who of [
      { user_id: "other", tenant_id: "tenant-a" },
      { user_id: "user-a", tenant_id: "other" },
    ]) {
      await expect(
        authorizeCLIForSession(
          request,
          "synthetic-token",
          session,
          "http://api.test",
          transport(who),
        ),
      ).rejects.toThrow();
    }
    await expect(
      authorizeCLIForSession(
        request,
        "synthetic-token",
        session,
        "http://api.test",
        transport(identity, [{ ...store, slug: "foreign-store" }]),
      ),
    ).rejects.toThrow();
  });
  it("fails closed when current membership is denied or its API is unavailable", async () => {
    const denied = vi.fn(async () =>
      Response.json({ error: "not_found" }, { status: 404 }),
    );
    await expect(
      authorizeCLIForSession(
        request,
        "synthetic-token",
        session,
        "http://api.test",
        denied,
      ),
    ).rejects.toThrow();
    expect(denied).toHaveBeenCalledTimes(1);
    const unavailable = vi.fn(async () => {
      throw new Error("outage");
    });
    await expect(
      authorizeCLIForSession(
        request,
        "synthetic-token",
        session,
        "http://api.test",
        unavailable,
      ),
    ).rejects.toThrow();
  });
});
