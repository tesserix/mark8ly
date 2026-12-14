import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

// begin/finishPasskeySignIn against the real auth-bff client, with only fetch mocked.

const cookiesSetSpy = vi.fn();
let headerMap: Map<string, string>;

vi.mock("next/headers", () => ({
  headers: async () => ({ get: (key: string) => headerMap.get(key.toLowerCase()) ?? null }),
  cookies: async () => ({ set: cookiesSetSpy, getAll: () => [] }),
}));

vi.mock("@/lib/api/platform-api", async () => {
  const actual = await vi.importActual<typeof import("@/lib/api/platform-api")>("@/lib/api/platform-api");
  return { ...actual, listMemberTenants: vi.fn(async () => [{ tenant_id: "t1" }, { tenant_id: "t2" }]) };
});

import { beginPasskeySignIn, finishPasskeySignIn } from "./actions";

const fetchMock = vi.fn();
const credential = {
  id: "c",
  rawId: "c",
  response: { authenticatorData: "a", clientDataJSON: "c", signature: "s" },
  clientExtensionResults: {},
  type: "public-key" as const,
};

beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  headerMap = new Map([["host", "bondi-admin.mark8ly.com"]]);
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.clearAllMocks();
});

const beginBody = () => Response.json({ data: { challenge_id: "ch", options: { publicKey: { challenge: "x" } } } });

describe("beginPasskeySignIn", () => {
  it("sends the request's Origin header", async () => {
    headerMap.set("origin", "https://admin.mark8ly.com");
    fetchMock.mockResolvedValue(beginBody());
    const r = await beginPasskeySignIn();
    expect(r).toEqual({ ok: true, data: { challengeId: "ch", options: { challenge: "x" } } });
    expect(JSON.parse(fetchMock.mock.calls[0]![1].body)).toEqual({ origin: "https://admin.mark8ly.com" });
  });

  it("falls back to https://host without an Origin header", async () => {
    fetchMock.mockResolvedValue(beginBody());
    await beginPasskeySignIn();
    expect(JSON.parse(fetchMock.mock.calls[0]![1].body)).toEqual({ origin: "https://bondi-admin.mark8ly.com" });
  });

  it("answers not_found when passkeys are off", async () => {
    fetchMock.mockResolvedValue(new Response("404 page not found", { status: 404 }));
    expect(await beginPasskeySignIn()).toMatchObject({ ok: false, code: "not_found" });
  });
});

describe("finishPasskeySignIn", () => {
  it("forwards the session cookie and flags the store picker", async () => {
    fetchMock.mockResolvedValue(
      new Response(JSON.stringify({ data: { uid: "u1", email: "a@b.co", tenant_id: "t1" } }), {
        status: 200,
        headers: { "Set-Cookie": "m8_session=abc; Path=/; HttpOnly; Secure" },
      }),
    );
    const r = await finishPasskeySignIn({ challengeId: "ch", credential });
    expect(r).toEqual({
      ok: true,
      data: { tenantId: "t1", multipleTenants: true, mfaRequired: false, emailOtpRequired: false },
    });
    expect(cookiesSetSpy).toHaveBeenCalledWith(expect.objectContaining({ name: "m8_session", value: "abc", httpOnly: true }));
  });

  it("passkey sign-in does not set the offer cookie", async () => {
    fetchMock.mockResolvedValue(
      new Response(JSON.stringify({ data: { uid: "u1", email: "a@b.co", tenant_id: "t1" } }), {
        status: 200,
        headers: { "Set-Cookie": "m8_session=abc; Path=/; HttpOnly; Secure" },
      }),
    );
    await finishPasskeySignIn({ challengeId: "ch", credential });
    expect(cookiesSetSpy).not.toHaveBeenCalledWith(expect.objectContaining({ name: "m8_offer_passkey" }));
  });

  it("a refused assertion reads as a passkey failure", async () => {
    fetchMock.mockResolvedValue(Response.json({ error: "invalid_credentials" }, { status: 401 }));
    expect(await finishPasskeySignIn({ challengeId: "ch", credential })).toEqual({
      ok: false,
      code: "invalid_credentials",
      message: "That passkey didn't work. Try again or use your password.",
    });
  });
});
