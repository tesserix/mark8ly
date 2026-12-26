import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import path from "node:path";

import { isSupportedStoreCountry } from "@repo/ui/shipping-countries";

describe("store countries", () => {
  it("accepts carrier countries and refuses the rest", () => {
    for (const c of ["AU", "in", "IE", "NZ", "US", "gb", "CA", "DE"]) expect(isSupportedStoreCountry(c)).toBe(true);
    // Easyship-only countries were opened and closed again (26 Dec 2026).
    for (const c of ["BE", "HK", "SG", "JP", "se", "GR", "MX", "BR", "ID", "PH", "VN", "LI", ""]) expect(isSupportedStoreCountry(c)).toBe(false);
  });

  it("the add-a-store page filters to the same countries as sign-up", () => {
    const page = readFileSync(path.join(__dirname, "../app/(admin)/settings/stores/page.tsx"), "utf8");
    expect(page).toMatch(/listCountries\(\)\.then\(\(all\) => all\.filter\(\(c\) => isSupportedStoreCountry\(c\.code\)\)\)/);
  });
});
