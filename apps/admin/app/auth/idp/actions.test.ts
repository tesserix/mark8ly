import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

let headerMap: Map<string, string>;

const cookieSet = vi.fn();
vi.mock("next/headers", () => ({
  headers: async () => ({
    get: (key: string) => headerMap.get(key.toLowerCase()) ?? null,
  }),
  cookies: async () => ({ set: cookieSet }),
}));

vi.mock("@/lib/auth/auth-bff", async () => {
  const actual = await vi.importActual<typeof import("@/lib/auth/auth-bff")>(
    "@/lib/auth/auth-bff",
  );
  return {
    ...actual,
    startZitadelIDPIntent: vi.fn(),
    googleStart: vi.fn(),
  };
});

const flags = vi.hoisted(() => ({ on: true }));
vi.mock("@/lib/config", async () => {
  const actual = await vi.importActual<typeof import("@/lib/config")>("@/lib/config");
  return {
    ...actual,
    get cognitoGoogleSignIn() {
      return flags.on;
    },
  };
});

import { startZitadelIDPIntent, googleStart, AuthBffError } from "@/lib/auth/auth-bff";
import { startAdminGoogleSignIn, startCognitoGoogleSignIn } from "./actions";

const startZitadelIDPIntentMock = vi.mocked(startZitadelIDPIntent);

beforeEach(() => {
  // The real canonical host — the admin /login page (and this flow) is
  // reachable only here, not on a per-tenant `{slug}-admin.mark8ly.com`
  // subdomain.
  headerMap = new Map([["host", "admin.mark8ly.com"]]);
});

afterEach(() => {
  vi.clearAllMocks();
});

describe("startAdminGoogleSignIn", () => {
  it("builds the return_url from the request host and the supplied auth_request_id", async () => {
    startZitadelIDPIntentMock.mockResolvedValue("https://zitadel.example/idp/authorize");

    const result = await startAdminGoogleSignIn("ar-1");

    expect(result).toEqual({ ok: true, authUrl: "https://zitadel.example/idp/authorize" });
    expect(startZitadelIDPIntentMock).toHaveBeenCalledWith(
      "https://admin.mark8ly.com/auth/idp/finish?auth_request_id=ar-1",
    );
  });

  it("refuses without an auth_request_id rather than sending an empty one", async () => {
    const result = await startAdminGoogleSignIn("");

    expect(result.ok).toBe(false);
    expect(startZitadelIDPIntentMock).not.toHaveBeenCalled();
  });

  it("returns a generic message and logs the code when auth-bff rejects the request", async () => {
    startZitadelIDPIntentMock.mockRejectedValue(
      new AuthBffError(400, "invalid_return_url", "http_400"),
    );
    const errSpy = vi.spyOn(console, "error").mockImplementation(() => {});

    const result = await startAdminGoogleSignIn("ar-1");

    expect(result.ok).toBe(false);
    if (!result.ok) {
      expect(result.message).not.toContain("invalid_return_url");
      expect(result.message.length).toBeGreaterThan(0);
    }
    errSpy.mockRestore();
  });

  it("returns a generic message when there is no request host", async () => {
    headerMap = new Map();

    const result = await startAdminGoogleSignIn("ar-1");

    expect(result.ok).toBe(false);
    expect(startZitadelIDPIntentMock).not.toHaveBeenCalled();
  });
});

describe("startCognitoGoogleSignIn", () => {
  const googleStartMock = vi.mocked(googleStart);

  it("refuses without calling marketplace-api or setting a cookie when the flow is off", async () => {
    flags.on = false;
    try {
      const r = await startCognitoGoogleSignIn();
      expect(r.ok).toBe(false);
      expect(googleStartMock).not.toHaveBeenCalled();
      expect(cookieSet).not.toHaveBeenCalled();
    } finally {
      flags.on = true;
    }
  });

  afterEach(() => vi.unstubAllEnvs());

  it("sets the binding cookie on the session cookie domain and returns Google's URL", async () => {
    vi.stubEnv("SESSION_COOKIE_DOMAIN", ".dev.mark8ly.com");
    googleStartMock.mockResolvedValue({ authUrl: "https://accounts.google.com/a", binding: "bind-1" });

    const result = await startCognitoGoogleSignIn("https://bondi-admin.dev.mark8ly.com/orders");

    expect(result).toEqual({ ok: true, authUrl: "https://accounts.google.com/a" });
    expect(googleStartMock).toHaveBeenCalledWith("https://bondi-admin.dev.mark8ly.com/orders");
    expect(cookieSet).toHaveBeenCalledWith({
      name: "m8_google_bind",
      value: "bind-1",
      httpOnly: true,
      secure: true,
      sameSite: "lax",
      path: "/",
      domain: ".dev.mark8ly.com",
      maxAge: 600,
    });
  });

  it("drops a foreign returnUrl before it reaches marketplace-api", async () => {
    googleStartMock.mockResolvedValue({ authUrl: "https://accounts.google.com/a", binding: "b" });
    await startCognitoGoogleSignIn("https://evil.example/");
    expect(googleStartMock).toHaveBeenCalledWith(undefined);
  });

  it("returns the generic message and sets no cookie when the start fails", async () => {
    googleStartMock.mockRejectedValue(new AuthBffError(503, "not_configured", "HTTP 503"));
    const errSpy = vi.spyOn(console, "error").mockImplementation(() => {});

    const result = await startCognitoGoogleSignIn();

    expect(result).toEqual({ ok: false, message: "Sign-in is unavailable right now. Try again shortly." });
    expect(cookieSet).not.toHaveBeenCalled();
    errSpy.mockRestore();
  });
});
