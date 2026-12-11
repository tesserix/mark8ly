// The Cognito backend issues a one-hour access token and a refresh token.
// These pin what keeps a merchant signed in, and what signs them out.
import { createSessionRefresher, REFRESH_PATH, LOGOUT_PATH } from "@repo/mobile-shared/auth/session-refresh";
import { zitadelSession } from "@repo/mobile-shared/auth/zitadel-session";

jest.mock("expo-secure-store", () => {
  const mem: Record<string, string> = {};
  return {
    __mem: mem,
    getItemAsync: jest.fn(async (k: string) => mem[k] ?? null),
    setItemAsync: jest.fn(async (k: string, v: string) => {
      mem[k] = v;
    }),
    deleteItemAsync: jest.fn(async (k: string) => {
      delete mem[k];
    }),
  };
});

const mem = (jest.requireMock("expo-secure-store") as { __mem: Record<string, string> }).__mem;
const BASE = "https://api.mark8ly.test";

function ok(data: object) {
  return { ok: true, status: 200, json: async () => ({ data }) } as unknown as Response;
}

beforeEach(() => {
  for (const k of Object.keys(mem)) delete mem[k];
});

it("returns the stored token while it is fresh, without a network call", async () => {
  await zitadelSession.save("AT", "RT", 3600);
  const f = jest.fn();
  const r = createSessionRefresher(BASE, f as unknown as typeof fetch);
  await expect(r.accessToken()).resolves.toBe("AT");
  expect(f).not.toHaveBeenCalled();
});

it("renews a lapsed token once, however many requests ask at the same time", async () => {
  await zitadelSession.save("OLD", "RT", -10);
  const f = jest.fn().mockResolvedValue(ok({ access_token: "NEW", refresh_token: "RT2", expires_in: 3600 }));
  const r = createSessionRefresher(BASE, f as unknown as typeof fetch);
  const got = await Promise.all([r.accessToken(), r.accessToken(), r.accessToken()]);
  expect(got).toEqual(["NEW", "NEW", "NEW"]);
  expect(f).toHaveBeenCalledTimes(1);
  expect(f.mock.calls[0][0]).toBe(BASE + REFRESH_PATH);
  expect(JSON.parse(f.mock.calls[0][1].body)).toEqual({ refresh_token: "RT" });
  const saved = await zitadelSession.read();
  expect(saved?.refreshToken).toBe("RT2");
});

it("forgets the session when the server refuses the refresh token", async () => {
  await zitadelSession.save("OLD", "RT", -10);
  const f = jest.fn().mockResolvedValue({ ok: false, status: 401, json: async () => ({}) });
  const r = createSessionRefresher(BASE, f as unknown as typeof fetch);
  await expect(r.accessToken()).resolves.toBeNull();
  await expect(zitadelSession.read()).resolves.toBeNull();
});

it("keeps the session when offline", async () => {
  await zitadelSession.save("OLD", "RT", -10);
  const f = jest.fn().mockRejectedValue(new TypeError("Network request failed"));
  const r = createSessionRefresher(BASE, f as unknown as typeof fetch);
  await expect(r.forceRefresh()).resolves.toBeNull();
  expect((await zitadelSession.read())?.refreshToken).toBe("RT");
});

it("revokes the server session on sign-out and never throws", async () => {
  await zitadelSession.save("AT", "RT", 3600);
  const f = jest.fn().mockRejectedValue(new Error("offline"));
  const r = createSessionRefresher(BASE, f as unknown as typeof fetch);
  await expect(r.revoke()).resolves.toBeUndefined();
  expect(f.mock.calls[0][0]).toBe(BASE + LOGOUT_PATH);
});
