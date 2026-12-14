import { beforeEach, describe, expect, it, vi } from "vitest";

const { mem } = vi.hoisted(() => ({ mem: {} as Record<string, string> }));

vi.mock("expo-secure-store", () => ({
  getItemAsync: async (k: string) => mem[k] ?? null,
  setItemAsync: async (k: string, v: string) => {
    mem[k] = v;
  },
  deleteItemAsync: async (k: string) => {
    delete mem[k];
  },
}));

import { createZitadelSignIn } from "./zitadel-signin";
import { zitadelSession } from "./zitadel-session";

const BASE = "https://api.mark8ly.test";
const OPTIONS = { challenge: "c2lnbg", rpId: "mark8ly.com", userVerification: "required" };

function json(body: unknown, status = 200) {
  return { ok: status < 300, status, json: () => Promise.resolve(body) } as unknown as Response;
}

let fetchMock: ReturnType<typeof vi.fn>;

beforeEach(() => {
  for (const k of Object.keys(mem)) delete mem[k];
  fetchMock = vi.fn();
  globalThis.fetch = fetchMock as unknown as typeof fetch;
});

describe("passkeySignIn", () => {
  it("passkeySignIn posts begin then finish and returns tokens", async () => {
    fetchMock
      // go-webauthn wraps the request options as {publicKey: {...}}.
      .mockResolvedValueOnce(json({ data: { challenge_id: "ch-1", options: { publicKey: OPTIONS } } }))
      .mockResolvedValueOnce(
        json({
          data: {
            uid: "u1", email: "a@b.test", tenant_id: "t-1",
            access_token: "AT", refresh_token: "RT", expires_in: 3600,
          },
        }),
      );
    const getCredential = vi.fn(async (_options: string) => '{"id":"cred"}');
    const setTenantId = vi.fn();

    const out = await createZitadelSignIn(BASE).passkeySignIn("ios", getCredential, setTenantId);

    expect(out).toEqual({ kind: "signed_in", email: "a@b.test", tenantId: "t-1" });
    const [begin, finish] = fetchMock.mock.calls as [string, RequestInit][];
    expect(begin![0]).toBe(BASE + "/api/v1/mobile/admin/auth/passkey/login/begin");
    expect(JSON.parse(String(begin![1].body))).toEqual({ platform: "ios" });
    expect(JSON.parse(getCredential.mock.calls[0]![0])).toEqual(OPTIONS);
    expect(finish![0]).toBe(BASE + "/api/v1/mobile/admin/auth/passkey/login/finish");
    expect(JSON.parse(String(finish![1].body))).toEqual({
      challenge_id: "ch-1",
      credential: { id: "cred" },
      platform: "ios",
    });
    expect(await zitadelSession.accessTokenIfFresh()).toBe("AT");
    expect(setTenantId).toHaveBeenCalledWith("t-1");
  });

  it("passkeySignIn surfaces a cancel as no error", async () => {
    fetchMock.mockResolvedValueOnce(json({ data: { challenge_id: "ch-1", options: { publicKey: OPTIONS } } }));
    const setTenantId = vi.fn();

    // An empty credential is the adapter's "the merchant closed the sheet".
    const err = await createZitadelSignIn(BASE)
      .passkeySignIn("android", async () => "", setTenantId)
      .catch((e: unknown) => e);

    // The same silent code the Google and Apple sheets use: the screen shows nothing.
    expect(err).toMatchObject({ code: "cancelled", message: "" });
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(setTenantId).not.toHaveBeenCalled();
    expect(await zitadelSession.read()).toBeNull();
  });
});

describe("passkeyEligible", () => {
  async function signedIn() {
    await zitadelSession.save("AT", "RT", 3600);
  }

  it("is true only for a 200 saying eligible, sent with the stored bearer", async () => {
    await signedIn();
    fetchMock.mockResolvedValueOnce(json({ data: { eligible: true } }));
    expect(await createZitadelSignIn(BASE).passkeyEligible()).toBe(true);
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe(BASE + "/api/v1/mobile/admin/me/passkeys/eligibility");
    expect((init.headers as Record<string, string>).Authorization).toBe("Bearer AT");
  });

  it("is false for a demo account, passkeys off, an outage or no session", async () => {
    await signedIn();
    const flow = createZitadelSignIn(BASE);
    fetchMock.mockResolvedValueOnce(json({ data: { eligible: false } }));
    expect(await flow.passkeyEligible()).toBe(false);
    fetchMock.mockResolvedValueOnce(json({}, 404));
    expect(await flow.passkeyEligible()).toBe(false);
    fetchMock.mockRejectedValueOnce(new TypeError("offline"));
    expect(await flow.passkeyEligible()).toBe(false);
    await zitadelSession.clear();
    expect(await flow.passkeyEligible()).toBe(false);
  });
});
