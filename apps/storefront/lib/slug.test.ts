import { describe, expect, it } from "vitest";

import { isCustomDomain, slugFromHost } from "./slug";

describe("slugFromHost on the development base domain", () => {
  it("returns the store slug", () => {
    expect(slugFromHost("sugarcoat.dev.mark8ly.com")).toBe("sugarcoat");
    expect(slugFromHost("sugarcoat.mark8ly.com")).toBe("sugarcoat");
  });

  it("returns null for the apex, www and extra labels", () => {
    expect(slugFromHost("dev.mark8ly.com")).toBeNull();
    expect(slugFromHost("www.dev.mark8ly.com")).toBeNull();
    expect(slugFromHost("a.b.dev.mark8ly.com")).toBeNull();
  });

  it("does not treat development hosts as custom domains", () => {
    expect(isCustomDomain("sugarcoat.dev.mark8ly.com")).toBe(false);
    expect(isCustomDomain("shop.example.com")).toBe(true);
  });
});
