import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { AuthenticationResponseJSON } from "@simplewebauthn/browser";

import { AuthBffError, passkeyLoginBegin, passkeyLoginFinish } from "./auth-bff";

const fetchMock = vi.fn();

beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.stubEnv("MARKETPLACE_INTERNAL_AUTH_SECRET", "internal-secret");
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
  vi.clearAllMocks();
});

const credential = {
  id: "cred-1",
  rawId: "cred-1",
  response: { authenticatorData: "a", clientDataJSON: "c", signature: "s" },
  clientExtensionResults: {},
  type: "public-key",
} as AuthenticationResponseJSON;

describe("passkeyLoginBegin", () => {
  it("sends the origin with the internal secret and returns the publicKey options", async () => {
    fetchMock.mockResolvedValue(
      Response.json({
        data: { challenge_id: "ch-1", options: { publicKey: { challenge: "abc", rpId: "mark8ly.com" } } },
      }),
    );

    const out = await passkeyLoginBegin({ origin: "https://admin.mark8ly.com", userAgent: "UA" });

    expect(out).toEqual({ challengeId: "ch-1", options: { challenge: "abc", rpId: "mark8ly.com" } });
    const [url, init] = fetchMock.mock.calls[0]!;
    expect(url).toMatch(/\/auth\/passkey\/login\/begin$/);
    expect(JSON.parse(init.body)).toEqual({ origin: "https://admin.mark8ly.com" });
    expect(init.headers["X-Internal-Auth"]).toBe("internal-secret");
    expect(init.headers["User-Agent"]).toBe("UA");
  });

  it("throws a 404 AuthBffError when passkeys are off", async () => {
    fetchMock.mockResolvedValue(new Response("404 page not found", { status: 404 }));
    await expect(passkeyLoginBegin({ origin: "https://admin.mark8ly.com" })).rejects.toMatchObject({
      status: 404,
    });
  });
});

describe("passkeyLoginFinish", () => {
  it("passkeyLoginFinish forwards cookies", async () => {
    const headers = new Headers({ "Content-Type": "application/json" });
    headers.append("Set-Cookie", "m8_session=abc; Path=/; HttpOnly");
    headers.append("Set-Cookie", "m8_other=1; Path=/");
    fetchMock.mockResolvedValue(
      new Response(JSON.stringify({ data: { uid: "u1", email: "a@b.co", tenant_id: "t1" } }), {
        status: 200,
        headers,
      }),
    );

    const out = await passkeyLoginFinish({
      challengeId: "ch-1",
      credential,
      device: "",
      forwardedFor: "198.51.100.7",
    });

    expect(out).toMatchObject({ kind: "complete", uid: "u1", tenantId: "t1" });
    expect(out.setCookies).toEqual(["m8_session=abc; Path=/; HttpOnly", "m8_other=1; Path=/"]);
    const [url, init] = fetchMock.mock.calls[0]!;
    expect(url).toMatch(/\/auth\/passkey\/login\/finish$/);
    expect(JSON.parse(init.body)).toEqual({ challenge_id: "ch-1", credential, device: "" });
    expect(init.headers["X-Internal-Auth"]).toBe("internal-secret");
    expect(init.headers["X-Forwarded-For"]).toBe("198.51.100.7");
  });

  it("maps a refusal to AuthBffError with the server's code", async () => {
    fetchMock.mockResolvedValue(Response.json({ error: "invalid_credentials" }, { status: 401 }));
    const err = await passkeyLoginFinish({ challengeId: "ch-1", credential, device: "" }).catch((e) => e);
    expect(err).toBeInstanceOf(AuthBffError);
    expect(err).toMatchObject({ status: 401, code: "invalid_credentials" });
  });
});
