import { describe, expect, it } from "vitest";

import { isAllowedProxyCall, planDataFiles, planImageFiles } from "./assistedOnboarding";

const file = (name: string, size = 10, rel?: string) => {
  const f = new File([new Uint8Array(size)], name);
  if (rel) Object.defineProperty(f, "webkitRelativePath", { value: rel });
  return f;
};

describe("planDataFiles", () => {
  it("accepts csv and xlsx under data/", () => {
    const r = planDataFiles([file("products.csv"), file("all.xlsx")]);
    expect(r.ok.map((p) => p.path)).toEqual(["data/products.csv", "data/all.xlsx"]);
  });
  it("rejects other types, empty and oversized files", () => {
    const r = planDataFiles([file("run.exe"), file("e.csv", 0), file("big.csv", 11 * 1024 * 1024)]);
    expect(r.ok).toHaveLength(0);
    expect(r.rejected).toHaveLength(3);
  });
});

describe("planImageFiles", () => {
  it("re-roots the picked folder to images/", () => {
    const r = planImageFiles([file("1.jpg", 10, "my pics/products/blue-shirt/1.jpg")]);
    expect(r.ok[0].path).toBe("images/products/blue-shirt/1.jpg");
  });
  it("rejects unknown sections, svg and bad names, and skips dotfiles", () => {
    const r = planImageFiles([
      file("a.jpg", 10, "x/random/a.jpg"),
      file("l.svg", 10, "x/brand/l.svg"),
      file("a b.jpg", 10, "x/brand/a b.jpg"),
      file(".DS_Store", 10, "x/brand/.DS_Store"),
    ]);
    expect(r.ok).toHaveLength(0);
    expect(r.rejected).toHaveLength(3);
  });
});

describe("isAllowedProxyCall", () => {
  const id = "0b6f0c1e-7c2a-4f55-9d0e-1a2b3c4d5e6f";
  it("allows the owner's review calls", () => {
    expect(isAllowedProxyCall("POST", ["approve"])).toBe(true);
    expect(isAllowedProxyCall("POST", ["request-changes"])).toBe(true);
    expect(isAllowedProxyCall("GET", ["approve"])).toBe(false);
  });
  it("allows only the five known calls", () => {
    expect(isAllowedProxyCall("GET", undefined)).toBe(true);
    expect(isAllowedProxyCall("POST", ["uploads"])).toBe(true);
    expect(isAllowedProxyCall("POST", ["uploads", id, "complete"])).toBe(true);
    expect(isAllowedProxyCall("DELETE", ["files", id])).toBe(true);
    expect(isAllowedProxyCall("POST", ["submit"])).toBe(true);
  });
  it("refuses everything else", () => {
    expect(isAllowedProxyCall("DELETE", undefined)).toBe(false);
    expect(isAllowedProxyCall("GET", ["uploads"])).toBe(false);
    expect(isAllowedProxyCall("POST", ["files", id])).toBe(false);
    expect(isAllowedProxyCall("POST", ["uploads", "../x", "complete"])).toBe(false);
    expect(isAllowedProxyCall("GET", ["..", "billing"])).toBe(false);
  });
});

import { showDashboardAssistedCard } from "./assistedOnboarding";

describe("showDashboardAssistedCard", () => {
  const now = new Date("2026-12-20T00:00:00Z");
  const days = (n: number) => new Date(now.getTime() - n * 86_400_000).toISOString();

  it("shows while the store has no products, however old", () => {
    expect(showDashboardAssistedCard({ hasProduct: false, createdAt: days(90), now })).toBe(true);
  });
  it("shows within the first 30 days", () => {
    expect(showDashboardAssistedCard({ hasProduct: true, createdAt: days(29), now })).toBe(true);
  });
  it("hides for an older store that has products", () => {
    expect(showDashboardAssistedCard({ hasProduct: true, createdAt: days(31), now })).toBe(false);
  });
});
