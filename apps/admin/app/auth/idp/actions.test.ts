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

import { googleStart, AuthBffError } from "@/lib/auth/auth-bff";
import { startCognitoGoogleSignIn } from "./actions";

beforeEach(() => {
  // The real canonical host — the admin /login page (and this flow) is
  // reachable only here, not on a per-tenant `{slug}-admin.mark8ly.com`
  // subdomain.
  headerMap = new Map([["host", "admin.mark8ly.com"]]);
});

afterEach(() => {
  vi.clearAllMocks();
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
