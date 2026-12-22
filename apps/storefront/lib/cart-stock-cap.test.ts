import { describe, expect, it } from "vitest";

import { capToAvailable, variantTitle, type CartItem } from "./cart";

const line = (variantId: string, qty: number, extra: Partial<CartItem> = {}) =>
  ({ productId: "p", variantId, name: "Kurta", priceAmount: "899", qty, ...extra }) as CartItem;

describe("capToAvailable", () => {
  it("cuts a line down to the stock available", () => {
    const out = capToAvailable([line("S", 3)], new Map([["S", 2]]));
    expect(out.map((i) => i.qty)).toEqual([2]);
  });

  it("drops a line when none is left and leaves other variants alone", () => {
    const out = capToAvailable([line("L", 1), line("M", 4)], new Map([["L", 0]]));
    expect(out.map((i) => [i.variantId, i.qty])).toEqual([["M", 4]]);
  });

  it("shares the stock across lines of one variant, later lines first to give way", () => {
    const out = capToAvailable([line("S", 2), line("S", 2)], new Map([["S", 3]]));
    expect(out.map((i) => i.qty)).toEqual([2, 1]);
  });

  it("returns the same array when nothing exceeds stock", () => {
    const items = [line("S", 1)];
    expect(capToAvailable(items, new Map([["S", 5]]))).toBe(items);
  });
});


describe("variantTitle", () => {
  it("names the chosen options", () => {
    expect(variantTitle("Block Print Kurta", { option_values: [{ value: "M" }] })).toBe("Block Print Kurta – M");
    expect(variantTitle("Tee", { option_values: [{ value: "M" }, { value: "Blue" }] })).toBe("Tee – M / Blue");
  });
  it("keeps the plain title without options", () => {
    expect(variantTitle("Saree", { option_values: [] })).toBe("Saree");
    expect(variantTitle("Saree", undefined)).toBe("Saree");
  });
});
