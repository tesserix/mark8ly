import { beforeEach, expect, it, vi } from "vitest";
const mocks = vi.hoisted(() => ({
  cookie: vi.fn(),
  session: vi.fn(),
  stores: vi.fn(),
  grant: vi.fn(),
}));
vi.mock("next/headers", () => ({
  cookies: async () => ({ get: mocks.cookie }),
}));
vi.mock("@/lib/auth/session", () => ({ fetchSession: mocks.session }));
vi.mock("@/lib/auth/cli-session", () => ({
  cliStores: mocks.stores,
  issueCLIGrant: mocks.grant,
}));
import { prepareCLIConnection, approveCLIConnection } from "./actions";
const request = {
  admin: "https://wear-your-art-admin.mark8ly.com",
  callback: "http://127.0.0.1:12345/callback",
  state: "s".repeat(43),
  key: "k".repeat(392),
};
const store = { id: "store-a", name: "Wear Your Art", slug: "wear-your-art" };
beforeEach(() => {
  vi.clearAllMocks();
  mocks.cookie.mockReturnValue({ value: "synthetic-session" });
  mocks.session.mockResolvedValue({
    userId: "user-a",
    tenantId: "tenant-a",
    email: "owner@example.test",
  });
  mocks.stores.mockResolvedValue([store]);
  mocks.grant.mockReturnValue("synthetic-grant");
});
it("requires completed sign-in without issuing a credential", async () => {
  mocks.cookie.mockReturnValue(undefined);
  expect(await prepareCLIConnection(request)).toMatchObject({
    ok: false,
    code: "sign_in_required",
  });
  expect(mocks.stores).not.toHaveBeenCalled();
  expect(mocks.grant).not.toHaveBeenCalled();
});
it("reports access-check failure separately from missing sign-in and keeps diagnostics private", async () => {
  mocks.stores.mockRejectedValue(new Error("upstream-private-diagnostic"));
  const result = await prepareCLIConnection(request);
  expect(result).toMatchObject({ ok: false, code: "store_access_unavailable" });
  expect(JSON.stringify(result)).not.toContain("upstream-private-diagnostic");
  expect(mocks.grant).not.toHaveBeenCalled();
});
it("only issues the store-bound grant after explicit approval and fresh authorization", async () => {
  expect(await prepareCLIConnection(request)).toEqual({ ok: true, store });
  expect(mocks.grant).not.toHaveBeenCalled();
  mocks.stores.mockResolvedValue([]);
  expect(await approveCLIConnection(request)).toMatchObject({ ok: false });
  expect(mocks.grant).not.toHaveBeenCalled();
});

it("binds both explicitly approved permissions into the issued grant", async () => {
  expect(await approveCLIConnection(request, true, true)).toEqual({
    ok: true,
    token: "synthetic-grant",
  });
  expect(mocks.grant).toHaveBeenCalledWith(
    "synthetic-session",
    expect.objectContaining({ userId: "user-a" }),
    store,
    "https://admin.mark8ly.com",
    true,
    true,
  );
});
