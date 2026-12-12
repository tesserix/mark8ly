import { beforeEach, describe, expect, it, vi } from "vitest";
const mock = vi.hoisted(() => ({
  set: vi.fn(),
  host: "shop-admin.dev.mark8ly.com",
  on: true,
}));
vi.mock("next/headers", () => ({
  headers: async () => ({
    get: (key: string) => (key === "host" ? mock.host : null),
  }),
  cookies: async () => ({
    getAll: () => [{ name: "m8_session", value: "current-session" }],
    set: mock.set,
  }),
}));
vi.mock("@/lib/config", async () => ({
  ...(await vi.importActual("@/lib/config")),
  get cognitoGoogleSignIn() {
    return mock.on;
  },
}));
vi.mock("@/lib/auth/auth-bff", async () => ({
  ...(await vi.importActual("@/lib/auth/auth-bff")),
  googleLinkStart: vi.fn(),
}));
import { startGoogleOnlyAction } from "./actions";
import { AuthBffError, googleLinkStart } from "@/lib/auth/auth-bff";
beforeEach(() => {
  vi.clearAllMocks();
  mock.host = "shop-admin.dev.mark8ly.com";
  mock.on = true;
});
describe("start Google-only conversion", () => {
  it("passes the authenticated cookie and Security return URL then stores the browser binding", async () => {
    vi.mocked(googleLinkStart).mockResolvedValue({
      authUrl: "https://accounts.google.com/auth",
      binding: "binding",
    });
    expect(await startGoogleOnlyAction()).toEqual({
      ok: true,
      authUrl: "https://accounts.google.com/auth",
    });
    expect(googleLinkStart).toHaveBeenCalledWith(
      "m8_session=current-session",
      "https://shop-admin.dev.mark8ly.com/settings/security",
    );
    expect(mock.set).toHaveBeenCalledWith(
      expect.objectContaining({
        name: "m8_google_bind",
        httpOnly: true,
        value: "binding",
        maxAge: 600,
      }),
    );
  });
  it("requires a new login when the backend rejects an old session", async () => {
    vi.mocked(googleLinkStart).mockRejectedValue(
      new AuthBffError(401, "reauthentication_required", "HTTP 401"),
    );
    expect(await startGoogleOnlyAction()).toMatchObject({
      ok: false,
      reauthenticationRequired: true,
    });
    expect(mock.set).not.toHaveBeenCalled();
  });
  it("refuses an unrecognised host and a disabled Google flow", async () => {
    mock.host = "attacker.example";
    expect(await startGoogleOnlyAction()).toMatchObject({ ok: false });
    expect(googleLinkStart).not.toHaveBeenCalled();
    mock.on = false;
    expect(await startGoogleOnlyAction()).toMatchObject({ ok: false });
  });
});
