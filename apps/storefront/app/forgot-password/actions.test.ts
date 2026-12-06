import { beforeEach, describe, expect, it, vi } from "vitest";

// The reset email names the store the shopper is resetting for; the name is
// looked up on the server, never taken from the form.

vi.mock("@/lib/auth/auth-bff-customer", () => ({
  requestCustomerPasswordReset: vi.fn(async () => ({ kind: "ok" })),
  resetCustomerPassword: vi.fn(),
}));
vi.mock("@/lib/auth/current-store-name", () => ({
  currentStoreName: vi.fn(async () => "The Bondi Store"),
}));

import { requestCustomerPasswordReset } from "@/lib/auth/auth-bff-customer";
import { currentStoreName } from "@/lib/auth/current-store-name";
import { requestPasswordReset } from "./actions";

beforeEach(() => {
  vi.clearAllMocks();
});

describe("requestPasswordReset", () => {
  it("sends the current store's name with the reset request", async () => {
    expect(await requestPasswordReset({ email: " C@Example.com " })).toEqual({ ok: true });
    expect(requestCustomerPasswordReset).toHaveBeenCalledWith("c@example.com", "The Bondi Store");
  });

  it("still sends the reset when the store name is unknown", async () => {
    vi.mocked(currentStoreName).mockResolvedValueOnce(undefined);
    expect(await requestPasswordReset({ email: "c@example.com" })).toEqual({ ok: true });
    expect(requestCustomerPasswordReset).toHaveBeenCalledWith("c@example.com", undefined);
  });
});
