import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import path from "node:path";

import { isSupportedStoreCountry } from "@repo/ui/shipping-countries";

describe("store countries", () => {
  it("accepts carrier countries and refuses the rest", () => {
    for (const c of ["AU", "in", "IE", "NZ", "US", "BE", "HK", "SG", "JP", "se", "GR", "MX"]) expect(isSupportedStoreCountry(c)).toBe(true);
    for (const c of ["BR", "ID", "PH", "VN", "LI", ""]) expect(isSupportedStoreCountry(c)).toBe(false);
  });

  it("the add-a-store page filters to the same countries as sign-up", () => {
    const page = readFileSync(path.join(__dirname, "../app/(admin)/settings/stores/page.tsx"), "utf8");
    expect(page).toMatch(/listCountries\(\)\.then\(\(all\) => all\.filter\(\(c\) => isSupportedStoreCountry\(c\.code\)\)\)/);
  });
});
