import { afterEach, describe, expect, it, vi } from "vitest";

import {
  AuthBffCustomerError,
  redeemCognitoGoogle,
  registerCustomerAccount,
  requestCustomerPasswordReset,
  resetCustomerPassword,
  verifyCustomerCredential,
  verifyCustomerEmailCode,
} from "./auth-bff-customer";

const SECRET_PASSWORD = "correct-horse-battery-staple";
const SECRET_TEST_CODE = "A1B2C3"; // low-entropy, test-only — never a live credential

function stubFetch(status: number, body: unknown) {
  const res = new Response(JSON.stringify(body), {
    status,
    headers: { "content-type": "application/json" },
  });
  const fn = vi.fn().mockResolvedValue(res);
  vi.stubGlobal("fetch", fn);
  return fn;
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("verifyCustomerCredential", () => {
  const loginArgs = {
    loginName: "customer@example.com",
    password: SECRET_PASSWORD,
  };

  it("sends the exact snake_case wire fields for /auth/customer/login", async () => {
    const fetchMock = stubFetch(200, {
      data: { uid: "u1", email: "customer@example.com" },
    });

    await verifyCustomerCredential(loginArgs);

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0]!;
    expect(url).toBe("http://localhost:8088/auth/customer/login");
    const parsedBody = JSON.parse(init.body as string);
    expect(parsedBody).toEqual({
      login_name: "customer@example.com",
      password: SECRET_PASSWORD,
    });
  });

  it("maps a 2xx identity response to the completed outcome", async () => {
    stubFetch(200, { data: { uid: "u1", email: "customer@example.com" } });

    const outcome = await verifyCustomerCredential(loginArgs);

    expect(outcome).toEqual({
      kind: "complete",
      uid: "u1",
      email: "customer@example.com",
    });
  });

  it("fails closed on a step-up shape it has no screen for, even with an identity", async () => {
    stubFetch(200, { totp_required: true, data: { uid: "u1", email: "customer@example.com" } });
    await expect(verifyCustomerCredential(loginArgs)).rejects.toBeInstanceOf(AuthBffCustomerError);

    stubFetch(200, { handoff_url: "https://example.test/ui", data: { uid: "u1", email: "customer@example.com" } });
    await expect(verifyCustomerCredential(loginArgs)).rejects.toBeInstanceOf(AuthBffCustomerError);
  });

  it("collapses a 401 to the single rejected outcome regardless of which error the server logged internally", async () => {
    stubFetch(401, { error: "invalid_credentials" });

    const outcome = await verifyCustomerCredential(loginArgs);

    expect(outcome).toEqual({ kind: "rejected" });
  });

  it("does not distinguish a 401 by response body content (no enumeration oracle)", async () => {
    // Same status, arbitrary/different error body — must still collapse
    // to the identical outcome as the canonical invalid_credentials case.
    stubFetch(401, { error: "user_not_found_but_should_never_say_so" });

    const outcome = await verifyCustomerCredential(loginArgs);

    expect(outcome).toEqual({ kind: "rejected" });
  });

  it("surfaces a 401 email_not_verified as its own outcome instead of collapsing it", async () => {
    // Unlike invalid_credentials above, this ONE 401 code is
    // safe to distinguish — reaching it already required
    // CreatePasswordSession to succeed (see customer_handler.go:363-369),
    // so the caller already holds the correct password.
    stubFetch(401, { error: "email_not_verified" });

    const outcome = await verifyCustomerCredential(loginArgs);

    expect(outcome).toEqual({ kind: "email_not_verified" });
  });

  it("still collapses a 401 with an unrecognised error code to rejected", async () => {
    stubFetch(401, { error: "some_future_code_this_client_does_not_know" });

    const outcome = await verifyCustomerCredential(loginArgs);

    expect(outcome).toEqual({ kind: "rejected" });
  });

  it("still collapses a 401 with no error field at all to rejected", async () => {
    stubFetch(401, {});

    const outcome = await verifyCustomerCredential(loginArgs);

    expect(outcome).toEqual({ kind: "rejected" });
  });

  it("throws a distinguishable error on a 5xx, not the credential-rejection outcome", async () => {
    stubFetch(503, { error: "unavailable" });

    await expect(verifyCustomerCredential(loginArgs)).rejects.toBeInstanceOf(
      AuthBffCustomerError,
    );
    await expect(verifyCustomerCredential(loginArgs)).rejects.toMatchObject({
      status: 503,
    });
  });

  it("throws a distinguishable error on a transport failure", async () => {
    const fn = vi.fn().mockRejectedValue(new Error("ECONNREFUSED"));
    vi.stubGlobal("fetch", fn);

    const rejection = verifyCustomerCredential(loginArgs);
    await expect(rejection).rejects.toBeInstanceOf(AuthBffCustomerError);
    await expect(rejection).rejects.toMatchObject({ status: 0 });
  });

  it("never lets the password appear in a thrown error", async () => {
    stubFetch(500, { error: "internal_error" });

    try {
      await verifyCustomerCredential(loginArgs);
      throw new Error("expected verifyCustomerCredential to throw");
    } catch (err) {
      expect(err).toBeInstanceOf(AuthBffCustomerError);
      const serialised = JSON.stringify(err) + String((err as Error).message) + String((err as Error).stack);
      expect(serialised).not.toContain(SECRET_PASSWORD);
    }
  });

  it("never lets the password appear in a rejection outcome value", async () => {
    stubFetch(401, { error: "invalid_credentials" });

    const outcome = await verifyCustomerCredential(loginArgs);

    expect(JSON.stringify(outcome)).not.toContain(SECRET_PASSWORD);
  });
});

// The X-Internal-Auth header is what stops /auth/customer/login from being
// a credential-validity oracle over every shopper. These pin that this server-side-only
// client actually sends it, and that it never comes from a NEXT_PUBLIC_*
// variable (which would ship the secret to the browser bundle).
describe("internal auth header", () => {
  const loginArgs = {
    loginName: "customer@example.com",
    password: SECRET_PASSWORD,
  };
  afterEach(() => {
    vi.unstubAllEnvs();
  });

  it("sends X-Internal-Auth on /auth/customer/login", async () => {
    vi.stubEnv("MARKETPLACE_INTERNAL_AUTH_SECRET", "s3cret-internal");
    const fetchMock = stubFetch(200, {
      data: { uid: "u1", email: "customer@example.com" },
    });

    await verifyCustomerCredential(loginArgs);

    const [, init] = fetchMock.mock.calls[0]!;
    const headers = init.headers as Record<string, string>;
    expect(headers["X-Internal-Auth"]).toBe("s3cret-internal");
  });

  it("never reads the secret from a NEXT_PUBLIC_ variable", async () => {
    vi.stubEnv("MARKETPLACE_INTERNAL_AUTH_SECRET", "");
    vi.stubEnv("NEXT_PUBLIC_MARKETPLACE_INTERNAL_AUTH_SECRET", "leaked");
    const fetchMock = stubFetch(200, {
      data: { uid: "u1", email: "customer@example.com" },
    });

    await verifyCustomerCredential(loginArgs);

    const [, init] = fetchMock.mock.calls[0]!;
    const headers = init.headers as Record<string, string>;
    expect(headers["X-Internal-Auth"]).toBeUndefined();
    expect(JSON.stringify(init)).not.toContain("leaked");
  });
});

describe("registerCustomerAccount", () => {
  const registerArgs = {
    email: "newcustomer@example.com",
    password: SECRET_PASSWORD,
  };

  it("sends the exact snake_case wire fields for /auth/customer/register", async () => {
    const fetchMock = stubFetch(200, {
      data: { uid: "u-new", email: registerArgs.email },
    });

    await registerCustomerAccount(registerArgs);

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0]!;
    expect(url).toBe("http://localhost:8088/auth/customer/register");
    const parsedBody = JSON.parse(init.body as string);
    expect(parsedBody).toEqual({
      email: registerArgs.email,
      password: SECRET_PASSWORD,
    });
  });

  it("passes the store name for the branded verification email", async () => {
    const fetchMock = stubFetch(200, { data: { uid: "u-new", email: registerArgs.email } });
    await registerCustomerAccount({ ...registerArgs, storeName: "The Bondi Store" });
    expect(JSON.parse(fetchMock.mock.calls[0]![1].body as string).store_name).toBe("The Bondi Store");
  });

  it("maps a 2xx identity response to the created outcome", async () => {
    stubFetch(200, { data: { uid: "u-new", email: registerArgs.email } });

    const outcome = await registerCustomerAccount(registerArgs);

    expect(outcome).toEqual({
      kind: "created",
      uid: "u-new",
      email: registerArgs.email,
    });
  });

  it.each([
    ["email_taken", 409],
    ["email_ambiguous", 409],
    ["weak_password", 400],
    ["verification_email_failed", 503],
    ["unavailable", 503],
  ])(
    "maps %s (%i) to a distinct failed outcome, not a thrown error",
    async (code, status) => {
      stubFetch(status, { error: code });

      const outcome = await registerCustomerAccount(registerArgs);

      expect(outcome).toEqual({ kind: "failed", code });
    },
  );

  it("email_taken and weak_password stay distinguishable from each other", async () => {
    stubFetch(409, { error: "email_taken" });
    const taken = await registerCustomerAccount(registerArgs);

    stubFetch(400, { error: "weak_password" });
    const weak = await registerCustomerAccount(registerArgs);

    expect(taken).toEqual({ kind: "failed", code: "email_taken" });
    expect(weak).toEqual({ kind: "failed", code: "weak_password" });
    expect(taken).not.toEqual(weak);
  });

  it("throws (not a failed outcome) on a transport failure", async () => {
    const fn = vi.fn().mockRejectedValue(new Error("ECONNREFUSED"));
    vi.stubGlobal("fetch", fn);

    await expect(registerCustomerAccount(registerArgs)).rejects.toBeInstanceOf(
      AuthBffCustomerError,
    );
  });

  it("rejects a 2xx body missing/mistyped email as unrecognised, rather than passing `undefined` through as if it were a real address", async () => {
    // If the server ever stopped sending `email`, the untyped field would
    // otherwise flow straight into a `email: string`-typed outcome — and
    // from there into signPendingSignup, which would happily sign the
    // literal string "undefined" (see app/create-account/actions.ts).
    stubFetch(200, { data: { uid: "u-new" } });

    const outcome = await registerCustomerAccount(registerArgs);

    expect(outcome).toEqual({ kind: "failed", code: "unrecognised_response_shape" });
  });

  it("sends X-Internal-Auth", async () => {
    vi.stubEnv("MARKETPLACE_INTERNAL_AUTH_SECRET", "s3cret-internal");
    const fetchMock = stubFetch(200, {
      data: { uid: "u-new", email: registerArgs.email },
    });

    await registerCustomerAccount(registerArgs);

    const [, init] = fetchMock.mock.calls[0]!;
    const headers = init.headers as Record<string, string>;
    expect(headers["X-Internal-Auth"]).toBe("s3cret-internal");
    vi.unstubAllEnvs();
  });
});

describe("verifyCustomerEmailCode", () => {
  const verifyArgs = { uid: "u-new", code: SECRET_TEST_CODE };

  it("sends the exact snake_case wire fields for /auth/customer/verify-email", async () => {
    const fetchMock = stubFetch(200, { data: { verified: true } });

    await verifyCustomerEmailCode(verifyArgs);

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0]!;
    expect(url).toBe("http://localhost:8088/auth/customer/verify-email");
    const parsedBody = JSON.parse(init.body as string);
    expect(parsedBody).toEqual({ uid: "u-new", code: SECRET_TEST_CODE });
  });

  it("maps a 2xx response to the verified outcome", async () => {
    stubFetch(200, { data: { verified: true } });

    const outcome = await verifyCustomerEmailCode(verifyArgs);

    expect(outcome).toEqual({ kind: "verified" });
  });

  it.each([
    ["invalid_verification_code", 400],
    ["unavailable", 503],
  ])("maps %s (%i) to a distinct failed outcome, not a thrown error", async (code, status) => {
    stubFetch(status, { error: code });

    const outcome = await verifyCustomerEmailCode(verifyArgs);

    expect(outcome).toEqual({ kind: "failed", code });
  });

  it("throws (not a failed outcome) on a transport failure", async () => {
    const fn = vi.fn().mockRejectedValue(new Error("ECONNREFUSED"));
    vi.stubGlobal("fetch", fn);

    await expect(verifyCustomerEmailCode(verifyArgs)).rejects.toBeInstanceOf(
      AuthBffCustomerError,
    );
  });

  it("never logs or otherwise surfaces the verification code", async () => {
    const consoleErrorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    const consoleLogSpy = vi.spyOn(console, "log").mockImplementation(() => {});
    stubFetch(400, { error: "invalid_verification_code" });

    const outcome = await verifyCustomerEmailCode(verifyArgs);

    expect(JSON.stringify(outcome)).not.toContain(SECRET_TEST_CODE);
    for (const call of [...consoleErrorSpy.mock.calls, ...consoleLogSpy.mock.calls]) {
      expect(JSON.stringify(call)).not.toContain(SECRET_TEST_CODE);
    }
    consoleErrorSpy.mockRestore();
    consoleLogSpy.mockRestore();
  });

  it("sends X-Internal-Auth", async () => {
    vi.stubEnv("MARKETPLACE_INTERNAL_AUTH_SECRET", "s3cret-internal");
    const fetchMock = stubFetch(200, { data: { verified: true } });

    await verifyCustomerEmailCode(verifyArgs);

    const [, init] = fetchMock.mock.calls[0]!;
    const headers = init.headers as Record<string, string>;
    expect(headers["X-Internal-Auth"]).toBe("s3cret-internal");
    vi.unstubAllEnvs();
  });
});

describe("against marketplace-api", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
  });

  function cognito() {
    vi.stubEnv("MARKETPLACE_API_URL", "https://api.example.test");
    vi.stubEnv("MARKETPLACE_INTERNAL_AUTH_SECRET", "internal-s3cret");
  }

  it("sends login to marketplace-api with the internal secret", async () => {
    cognito();
    const fetchMock = stubFetch(200, { data: { uid: "sub-1", email: "c@example.com" } });

    const outcome = await verifyCustomerCredential({ loginName: "c@example.com", password: SECRET_PASSWORD });

    const [url, init] = fetchMock.mock.calls[0]!;
    expect(url).toBe("https://api.example.test/auth/customer/login");
    expect((init.headers as Record<string, string>)["X-Internal-Auth"]).toBe("internal-s3cret");
    expect(outcome).toEqual({ kind: "complete", uid: "sub-1", email: "c@example.com" });
  });

  it("maps 401 not_confirmed to email_not_verified", async () => {
    cognito();
    stubFetch(401, { error: "not_confirmed" });

    const outcome = await verifyCustomerCredential({ loginName: "c@example.com", password: SECRET_PASSWORD });

    expect(outcome).toEqual({ kind: "email_not_verified" });
  });

  it("sends the email with verify-email (Cognito confirms by username)", async () => {
    cognito();
    const fetchMock = stubFetch(200, { data: { verified: true } });

    await verifyCustomerEmailCode({ uid: "sub-1", email: "c@example.com", code: SECRET_TEST_CODE });

    expect(JSON.parse(fetchMock.mock.calls[0]![1].body as string)).toEqual({
      uid: "sub-1",
      email: "c@example.com",
      code: SECRET_TEST_CODE,
    });
  });

  it("passes the store name for the branded reset email", async () => {
    cognito();
    const fetchMock = stubFetch(200, { data: { sent: true } });
    await requestCustomerPasswordReset("c@example.com", "The Bondi Store");
    expect(JSON.parse(fetchMock.mock.calls[0]![1].body as string)).toEqual({
      email: "c@example.com",
      store_name: "The Bondi Store",
    });
  });

  it("requests and redeems a password reset code", async () => {
    cognito();
    let fetchMock = stubFetch(200, { data: { sent: true } });
    expect(await requestCustomerPasswordReset("c@example.com")).toEqual({ kind: "ok" });
    expect(fetchMock.mock.calls[0]![0]).toBe("https://api.example.test/auth/customer/forgot");

    fetchMock = stubFetch(400, { error: "invalid_code" });
    expect(
      await resetCustomerPassword({ email: "c@example.com", code: SECRET_TEST_CODE, newPassword: SECRET_PASSWORD }),
    ).toEqual({ kind: "failed", code: "invalid_code" });
    expect(JSON.parse(fetchMock.mock.calls[0]![1].body as string)).toEqual({
      email: "c@example.com",
      code: SECRET_TEST_CODE,
      new_password: SECRET_PASSWORD,
    });
  });

  it("redeems a Google handoff code with the browser binding", async () => {
    cognito();
    const fetchMock = stubFetch(200, { data: { uid: "sub-1", email: "c@example.com" } });

    const outcome = await redeemCognitoGoogle({ handoffCode: "hc-1", storeSlug: "bondi", binding: "bind-1" });

    const [url, init] = fetchMock.mock.calls[0]!;
    expect(url).toBe("https://api.example.test/auth/google/redeem");
    expect(JSON.parse(init.body as string)).toEqual({ handoff_code: "hc-1", store_slug: "bondi", binding: "bind-1" });
    expect(outcome).toEqual({ kind: "complete", uid: "sub-1", email: "c@example.com" });
  });

  it.each([
    ["empty uid", { uid: "", email: "c@example.com" }],
    ["empty email", { uid: "sub-1", email: "" }],
    ["missing email", { uid: "sub-1" }],
  ])("rejects a Google redeem answer with %s", async (_n, data) => {
    cognito();
    stubFetch(200, { data });

    const outcome = await redeemCognitoGoogle({ handoffCode: "hc-1", storeSlug: "bondi", binding: "bind-1" });

    expect(outcome).toEqual({ kind: "failed", code: "unrecognised_response_shape" });
  });

});
