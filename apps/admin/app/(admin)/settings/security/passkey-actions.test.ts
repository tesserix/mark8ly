import { beforeEach, describe, expect, it, vi } from "vitest";
vi.mock("next/headers", () => ({
  headers: async () => ({ get: () => null }),
  cookies: async () => ({ getAll: () => [{ name: "m8_session", value: "s" }], set: vi.fn() }),
}));
vi.mock("@/lib/auth/auth-bff", async () => ({
  ...(await vi.importActual("@/lib/auth/auth-bff")),
  passkeyManage: vi.fn(),
}));
import { listPasskeysAction } from "./passkey-actions";
import { AuthBffError, passkeyManage } from "@/lib/auth/auth-bff";

beforeEach(() => vi.clearAllMocks());

describe("listPasskeysAction", () => {
  // The /auth/passkeys routes are unmounted when passkeys are off on this stage.
  it("treats a 404 as passkeys off, not a load failure", async () => {
    vi.mocked(passkeyManage).mockRejectedValue(new AuthBffError(404, "http_404", "x"));
    expect(await listPasskeysAction()).toEqual({ ok: true, data: { eligible: false, passkeys: [] } });
  });

  it("keeps any other failure as an error", async () => {
    vi.mocked(passkeyManage).mockRejectedValue(new AuthBffError(500, "internal_error", "x"));
    expect(await listPasskeysAction()).toMatchObject({ ok: false, code: "internal_error" });
  });
});
