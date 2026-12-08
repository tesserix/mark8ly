import { test, expect } from "@playwright/test";

import {
  INDIA_COST_TABLE,
  REGIONS,
  allVendors,
  monthlyCost,
} from "../../lib/competitors";

test.describe("competitor comparison data", () => {
  test("every competitor has at least one https source URL", () => {
    for (const v of allVendors()) {
      expect(v.sources.length, `${v.id} has no source`).toBeGreaterThan(0);
      for (const s of v.sources) {
        expect(() => new URL(s.url), `${v.id}: ${s.url}`).not.toThrow();
        expect(s.url.startsWith("https://"), `${v.id}: ${s.url}`).toBe(true);
      }
    }
  });

  test("every row has mark8ly plus one value per vendor", () => {
    for (const region of Object.values(REGIONS)) {
      for (const row of region.rows) {
        expect(row.values, `${region.id}/${row.label}`).toHaveLength(
          region.vendors.length + 1,
        );
      }
    }
  });

  test("worked India costs match the stated plan and fee figures", () => {
    const byName = Object.fromEntries(
      INDIA_COST_TABLE.rows.map((r) => [r.name, r.costs]),
    );
    // ₹1,994 + 2% of ₹30,000; ₹299 + 3.99% of ₹50,000; Dukaan fee caps do not bite at ₹1,000 orders.
    expect(byName["Mark8ly Studio"]).toEqual([1299, 1299, 1299, 1299]);
    expect(byName["Shopify Basic"]![1]).toBe(2594);
    expect(byName["Dukaan Starter"]![2]).toBe(2294);
    expect(byName["Dukaan Growth"]![3]).toBe(4979);
    expect(byName["Instamojo Starter"]![0]).toBe(1113);
  });

  test("Dukaan's per-order cap applies on large orders", () => {
    const starter = { name: "x", plan: 0, pct: 0.0399, perOrder: 0, capPerOrder: 200 };
    expect(monthlyCost(starter, 25_000, 25_000)).toBe(200);
  });
});
