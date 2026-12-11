import { createZitadelSignIn } from "@repo/mobile-shared/auth/zitadel-signin";
import { ZitadelAuthError } from "@repo/mobile-shared/auth/zitadel-client";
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
const API = "https://api.mark8ly.com";

function respond(body: unknown, status = 200): jest.Mock {
  const calls = jest.fn();
  globalThis.fetch = jest.fn((url: unknown, init: unknown) => {
    calls(url, init);
    return Promise.resolve({
      ok: status < 300,
      status,
      json: () => Promise.resolve(body),
    } as unknown as Response);
  }) as unknown as typeof fetch;
  return calls;
}

const bodyOf = (calls: jest.Mock, i = 0) =>
  JSON.parse((calls.mock.calls[i][1] as { body: string }).body);

beforeEach(() => {
  for (const k of Object.keys(mem)) delete mem[k];
});

describe("native Google and Apple sign-in", () => {
  it("sends the Google ID token and persists the session", async () => {
    const calls = respond({
      data: { uid: "u1", email: "a@b.test", tenant_id: "t-1", access_token: "AT", refresh_token: "RT", expires_in: 3600 },
    });
    const setTenantId = jest.fn();
    const out = await createZitadelSignIn(API).signInWithGoogle(async () => ({ idToken: "gtok" }), setTenantId);

    expect(out.kind).toBe("signed_in");
    expect(calls.mock.calls[0][0]).toBe(`${API}/api/v1/mobile/admin/auth/google`);
    expect(bodyOf(calls)).toEqual({ id_token: "gtok" });
    expect(await zitadelSession.accessTokenIfFresh()).toBe("AT");
    expect(setTenantId).toHaveBeenCalledWith("t-1");
  });

  it("sends Apple's token with the raw nonce", async () => {
    const calls = respond({ data: { tenant_id: "t-1", access_token: "AT", refresh_token: "RT", expires_in: 3600 } });
    await createZitadelSignIn(API).signInWithApple(async () => ({ idToken: "atok", nonce: "raw" }), jest.fn());
    expect(calls.mock.calls[0][0]).toBe(`${API}/api/v1/mobile/admin/auth/apple`);
    expect(bodyOf(calls)).toEqual({ id_token: "atok", nonce: "raw" });
  });

  it("returns a step-up and persists nothing", async () => {
    respond({ data: { email: "a@b.test", tenant_id: "t-1", email_otp_required: true, pending_token: "sealed" } });
    const setTenantId = jest.fn();
    const out = await createZitadelSignIn(API).signInWithGoogle(async () => ({ idToken: "gtok" }), setTenantId);
    expect(out).toMatchObject({ kind: "otp", pendingToken: "sealed" });
    expect(setTenantId).not.toHaveBeenCalled();
    expect(await zitadelSession.accessTokenIfFresh()).toBeNull();
  });

  it("treats a closed sheet as a silent cancel and calls no API", async () => {
    const calls = respond({});
    await expect(createZitadelSignIn(API).signInWithApple(async () => null, jest.fn())).rejects.toMatchObject({
      code: "cancelled",
    });
    expect(calls).not.toHaveBeenCalled();
  });

  it("maps a native SDK failure to the provider's own code", async () => {
    respond({});
    await expect(
      createZitadelSignIn(API).signInWithApple(async () => {
        throw new Error("boom");
      }, jest.fn()),
    ).rejects.toMatchObject({ code: "apple_sign_in_failed" });
    await expect(
      createZitadelSignIn(API).signInWithGoogle(async () => ({ idToken: "" }), jest.fn()),
    ).rejects.toMatchObject({ code: "google_sign_in_failed" });
  });

  it("keeps the server's error code and message", async () => {
    respond({ error: "no_account", message: "Apple hid your email" }, 401);
    const err = await createZitadelSignIn(API)
      .signInWithApple(async () => ({ idToken: "t", nonce: "n" }), jest.fn())
      .catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ZitadelAuthError);
    expect(err).toMatchObject({ code: "no_account", message: "Apple hid your email" });
  });
});
