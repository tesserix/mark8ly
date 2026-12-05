import { beforeEach, describe, expect, it, vi } from "vitest";

const host = vi.hoisted(() => ({ value: "bondi.mark8ly.com" as string | null }));

vi.mock("next/headers", () => ({
  headers: async () => ({ get: (k: string) => (k === "host" ? host.value : null) }),
}));
vi.mock("@/lib/slug", () => ({ resolveStoreSlug: vi.fn(async () => "bondi") }));
vi.mock("@/lib/api/platform-api", () => ({ fetchStoreBySlug: vi.fn() }));

import { fetchStoreBySlug } from "@/lib/api/platform-api";
import { currentStoreName } from "./current-store-name";

beforeEach(() => {
  vi.mocked(fetchStoreBySlug).mockReset();
});

describe("currentStoreName", () => {
  it("is the name of the store this host serves", async () => {
    vi.mocked(fetchStoreBySlug).mockResolvedValue({ name: "The Bondi Store" } as never);
    expect(await currentStoreName()).toBe("The Bondi Store");
    expect(fetchStoreBySlug).toHaveBeenCalledWith("bondi");
  });

  it("is undefined when the store cannot be looked up", async () => {
    vi.mocked(fetchStoreBySlug).mockResolvedValue(null);
    expect(await currentStoreName()).toBeUndefined();
    vi.mocked(fetchStoreBySlug).mockImplementation(async () => {
      throw new Error("down");
    });
    expect(await currentStoreName()).toBeUndefined();
  });
});
