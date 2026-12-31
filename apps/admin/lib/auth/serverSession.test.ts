import { describe, expect, it, vi } from "vitest";

vi.mock("next/headers", () => ({ headers: vi.fn() }));

import { isPrimaryOwner } from "./serverSession";

const tenant = { owner_user_id: "uid-main", owner_email: "Main@Example.test" };

describe("isPrimaryOwner (#1565)", () => {
  it("matches the main owner by id or by email", () => {
    expect(isPrimaryOwner(tenant, "uid-main", "")).toBe(true);
    expect(isPrimaryOwner(tenant, "other-id", "main@example.test")).toBe(true);
  });

  it("a co-owner is not the main owner", () => {
    expect(isPrimaryOwner(tenant, "uid-co", "co@example.test")).toBe(false);
    expect(isPrimaryOwner(tenant, "", "")).toBe(false);
  });
});
