import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

let headerMap: Map<string, string>;
const cookieSet = vi.fn();

vi.mock("next/headers", () => ({
  headers: async () => ({
    get: (key: string) => headerMap.get(key.toLowerCase()) ?? null,
  }),
  cookies: async () => ({ set: cookieSet }),
}));

vi.mock("@/lib/slug", () => ({
  resolveStoreSlug: async (host: string) => host.split(".")[0],
}));

vi.mock("@/lib/auth/auth-bff-customer", async () => {
  const actual = await vi.importActual<
    typeof import("@/lib/auth/auth-bff-customer")
  >("@/lib/auth/auth-bff-customer");
  return { ...actual, startCustomerIDPIntent: vi.fn(), startCognitoGoogle: vi.fn() };
});

import {
  startCognitoGoogle,
  startCustomerIDPIntent,
  AuthBffCustomerError,
} from "@/lib/auth/auth-bff-customer";
import { startCustomerGoogleSignIn } from "./actions";

const startCustomerIDPIntentMock = vi.mocked(startCustomerIDPIntent);

beforeEach(() => {
  headerMap = new Map([["host", "shop.mark8ly.com"]]);
  startCustomerIDPIntentMock.mockReset();
});

afterEach(() => {
  vi.clearAllMocks();
});

describe("startCustomerGoogleSignIn", () => {
  it("builds the finish route URL on this request's own host, carrying the requested dest", async () => {
    startCustomerIDPIntentMock.mockResolvedValue("https://zitadel.example.com/idp/auth/1");

    await startCustomerGoogleSignIn("/account");

    expect(startCustomerIDPIntentMock).toHaveBeenCalledWith(
      "https://shop.mark8ly.com/auth/idp/finish?dest=%2Faccount",
    );
  });

  it("carries a different allowlisted dest through unchanged", async () => {
    startCustomerIDPIntentMock.mockResolvedValue("https://zitadel.example.com/idp/auth/1");

    await startCustomerGoogleSignIn("/account/security");

    expect(startCustomerIDPIntentMock).toHaveBeenCalledWith(
      "https://shop.mark8ly.com/auth/idp/finish?dest=%2Faccount%2Fsecurity",
    );
  });

  it("falls back to /account for a dest outside the allowlist", async () => {
    startCustomerIDPIntentMock.mockResolvedValue("https://zitadel.example.com/idp/auth/1");

    // @ts-expect-error — exercising the runtime guard against a caller
    // that bypasses the type system.
    await startCustomerGoogleSignIn("https://evil.example.com");

    expect(startCustomerIDPIntentMock).toHaveBeenCalledWith(
      "https://shop.mark8ly.com/auth/idp/finish?dest=%2Faccount",
    );
  });

  it("returns { ok: true, authUrl } on success", async () => {
    startCustomerIDPIntentMock.mockResolvedValue("https://zitadel.example.com/idp/auth/1");

    const result = await startCustomerGoogleSignIn("/account");

    expect(result).toEqual({
      ok: true,
      authUrl: "https://zitadel.example.com/idp/auth/1",
    });
  });

  it("never lets AuthBffCustomerError's internal detail reach the returned message", async () => {
    startCustomerIDPIntentMock.mockRejectedValue(
      new AuthBffCustomerError(503, "zitadel_unavailable"),
    );

    const result = await startCustomerGoogleSignIn("/account");

    expect(result.ok).toBe(false);
    if (!result.ok) {
      expect(result.message).not.toContain("503");
      expect(result.message).not.toContain("zitadel_unavailable");
      expect(result.message.toLowerCase()).not.toContain("auth-bff");
    }
  });

  it("returns a generic failure when no request host is available", async () => {
    headerMap = new Map();

    const result = await startCustomerGoogleSignIn("/account");

    expect(result.ok).toBe(false);
    expect(startCustomerIDPIntentMock).not.toHaveBeenCalled();
  });
});

describe("startCustomerGoogleSignIn on Cognito", () => {
  const start = vi.mocked(startCognitoGoogle);

  beforeEach(() => {
    vi.stubEnv("NEXT_PUBLIC_AUTH_PROVIDER", "cognito");
    vi.stubEnv("NEXT_PUBLIC_GOOGLE_SIGNIN", "true");
    vi.stubEnv("STOREFRONT_BASE_DOMAIN", "dev.mark8ly.com");
    headerMap = new Map([["host", "bondi.dev.mark8ly.com"]]);
    start.mockReset();
    cookieSet.mockReset();
    start.mockResolvedValue({ kind: "ok", authUrl: "https://accounts.google.com/x", binding: "bind-1" });
  });

  afterEach(() => {
    vi.unstubAllEnvs();
  });

  it("starts a shopper flow for this store, sets the binding cookie on .<base>, and returns auth_url", async () => {
    const result = await startCustomerGoogleSignIn("/account/security");

    expect(start).toHaveBeenCalledWith({
      storeSlug: "bondi",
      returnTo: "https://bondi.dev.mark8ly.com/account/security",
    });
    expect(cookieSet).toHaveBeenCalledWith({
      name: "m8_google_bind",
      value: "bind-1",
      domain: ".dev.mark8ly.com",
      path: "/",
      httpOnly: true,
      secure: true,
      sameSite: "lax",
      maxAge: 600,
    });
    expect(result).toEqual({ ok: true, authUrl: "https://accounts.google.com/x" });
    expect(startCustomerIDPIntentMock).not.toHaveBeenCalled();
  });

  it("keeps the dest allowlist", async () => {
    // @ts-expect-error runtime guard
    await startCustomerGoogleSignIn("https://evil.example.com");
    expect(start.mock.calls[0]?.[0].returnTo).toBe("https://bondi.dev.mark8ly.com/account");
  });

  it.each([
    ["STOREFRONT_BASE_DOMAIN unset", "", "bondi.dev.mark8ly.com"],
    ["custom domain", "dev.mark8ly.com", "shop.mybrand.com"],
  ])("offers no Cognito flow when %s", async (_n, base, host) => {
    vi.stubEnv("STOREFRONT_BASE_DOMAIN", base);
    headerMap = new Map([["host", host]]);

    const result = await startCustomerGoogleSignIn("/account");

    expect(result).toEqual({ ok: false, message: "Google sign-in didn't complete. Try again." });
    expect(start).not.toHaveBeenCalled();
    expect(cookieSet).not.toHaveBeenCalled();
  });

  it("refuses with the flag off and sets no cookie", async () => {
    vi.stubEnv("NEXT_PUBLIC_GOOGLE_SIGNIN", "false");
    const result = await startCustomerGoogleSignIn("/account");
    expect(result.ok).toBe(false);
    expect(start).not.toHaveBeenCalled();
    expect(cookieSet).not.toHaveBeenCalled();
  });

  it("sets no cookie when the backend refuses", async () => {
    start.mockResolvedValue({ kind: "failed", code: "invalid_request" });
    const result = await startCustomerGoogleSignIn("/account");
    expect(result.ok).toBe(false);
    expect(cookieSet).not.toHaveBeenCalled();
  });
});
