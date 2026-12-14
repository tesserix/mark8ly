import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

// signInWithPassword against the real
// auth-bff client, with only fetch mocked: the request marketplace-api's
// POST /auth/login sees, and how each answer reaches the form.

const cookiesSetSpy = vi.fn();
let headerMap: Map<string, string>;

vi.mock("next/headers", () => ({
  headers: async () => ({
    get: (key: string) => headerMap.get(key.toLowerCase()) ?? null,
  }),
  cookies: async () => ({ set: cookiesSetSpy, getAll: () => [] }),
}));

vi.mock("@/lib/api/platform-api", async () => {
  const actual = await vi.importActual<typeof import("@/lib/api/platform-api")>(
    "@/lib/api/platform-api",
  );
  return { ...actual, listMemberTenants: vi.fn() };
});

import { listMemberTenants } from "@/lib/api/platform-api";
import { confirmEmailOTPLogin, confirmMFALogin, signInWithPassword } from "./actions";

const listMemberTenantsMock = vi.mocked(listMemberTenants);
const fetchMock = vi.fn();

function respond(status: number, body: unknown, setCookie?: string) {
  const headers = new Headers({ "Content-Type": "application/json" });
  if (setCookie) headers.append("Set-Cookie", setCookie);
  fetchMock.mockResolvedValue(new Response(JSON.stringify(body), { status, headers }));
}

const input = { email: "merchant@example.com", password: "pw" };

beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.stubEnv("MARKETPLACE_INTERNAL_AUTH_SECRET", "internal-secret");
  headerMap = new Map([
    ["user-agent", "Mozilla/5.0 test-client"],
    ["x-forwarded-for", "198.51.100.7"],
    ["cloudfront-viewer-country", "AU"],
    ["cf-ipcountry", "NZ"],
  ]);
  listMemberTenantsMock.mockResolvedValue([
    { tenant_id: "tenant-1", name: "The Bondi Store", role: "owner" },
  ]);
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
  vi.clearAllMocks();
});

describe("signInWithPassword", () => {
  it("posts email + password with the internal secret and the browser's device headers", async () => {
    respond(200, { data: { uid: "u1", email: input.email, tenant_id: "tenant-1" } });

    await signInWithPassword(input);

    const [url, init] = fetchMock.mock.calls[0]!;
    expect(String(url)).toMatch(/\/auth\/login$/);
    expect(JSON.parse(init.body)).toEqual({ email: input.email, password: "pw" });
    expect(init.headers).toMatchObject({
      "X-Internal-Auth": "internal-secret",
      "User-Agent": "Mozilla/5.0 test-client",
      "X-Forwarded-For": "198.51.100.7",
      "CloudFront-Viewer-Country": "AU",
      "CF-IPCountry": "NZ",
    });
  });

  it("treats {data:{uid,email,tenant_id}} as complete and forwards the session cookie", async () => {
    respond(200, { data: { uid: "u1", email: input.email, tenant_id: "tenant-1" } }, "m8_session=abc; Path=/; HttpOnly");

    const result = await signInWithPassword(input);

    expect(result).toEqual({
      ok: true,
      data: { tenantId: "tenant-1", multipleTenants: false, mfaRequired: false, emailOtpRequired: false },
    });
    expect(listMemberTenantsMock).toHaveBeenCalledWith("u1");
    expect(cookiesSetSpy).toHaveBeenCalledWith(expect.objectContaining({ name: "m8_session", value: "abc" }));
  });

  it("password sign-in sets the offer cookie", async () => {
    respond(200, { data: { uid: "u1", email: input.email, tenant_id: "tenant-1" } }, "m8_session=abc; Path=/; HttpOnly");

    await signInWithPassword(input);

    expect(cookiesSetSpy).toHaveBeenCalledWith(
      expect.objectContaining({ name: "m8_offer_passkey", value: "1", maxAge: 600, path: "/", sameSite: "lax", secure: true, httpOnly: true }),
    );
  });

  it("a step-up does not set the offer cookie yet", async () => {
    respond(200, { data: { uid: "u1", email: input.email, tenant_id: "tenant-1", mfa_required: true, email_otp_required: false } });

    await signInWithPassword(input);

    expect(cookiesSetSpy).not.toHaveBeenCalledWith(expect.objectContaining({ name: "m8_offer_passkey" }));
  });

  it("flags more than one tenant so the form lands on the picker", async () => {
    respond(200, { data: { uid: "u1", email: input.email, tenant_id: "tenant-1" } });
    listMemberTenantsMock.mockResolvedValue([
      { tenant_id: "tenant-1", name: "A", role: "owner" },
      { tenant_id: "tenant-2", name: "B", role: "staff" },
    ]);

    const result = await signInWithPassword(input);

    expect(result.ok && result.data.multipleTenants).toBe(true);
  });

  it("opens the emailed-code step on email_otp_required", async () => {
    respond(200, { data: { uid: "u1", email: input.email, tenant_id: "tenant-1", mfa_required: false, email_otp_required: true } });

    const result = await signInWithPassword(input);

    expect(result.ok && result.data.emailOtpRequired).toBe(true);
  });

  it.each([
    [401, "invalid_credentials", "Incorrect email or password."],
    [403, "not_confirmed", "Your email address isn't confirmed yet."],
    [403, "reset_required", "You need to reset your password"],
    [429, "too_many_attempts", "Too many sign-in attempts."],
  ])("answers %i %s with its own message", async (status, code, message) => {
    respond(status, { error: code });

    const result = await signInWithPassword(input);

    expect(result.ok).toBe(false);
    if (result.ok) return;
    expect(result.code).toBe(code);
    expect(result.message).toContain(message);
  });
});

describe("the step-up confirmations", () => {
  it.each([
    ["TOTP", () => confirmMFALogin("123456")],
    ["emailed code", () => confirmEmailOTPLogin("123456")],
  ])("%s success sets the offer cookie", async (_, confirm) => {
    respond(200, { data: { user_id: "u1", email: input.email, tenant_id: "tenant-1" } }, "m8_session=abc; Path=/; HttpOnly");

    expect((await confirm()).ok).toBe(true);

    expect(cookiesSetSpy).toHaveBeenCalledWith(expect.objectContaining({ name: "m8_offer_passkey", value: "1" }));
  });
});
