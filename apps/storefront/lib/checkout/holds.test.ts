import { describe, expect, it } from "vitest";

import type { CartItem } from "@/lib/cart";
import { holdItemsFromCart } from "./holds";

function item(overrides: Partial<CartItem>): CartItem {
  return {
    productId: "p1",
    variantId: "v1",
    handle: "widget",
    title: "Widget",
    priceAmount: "10.00",
    currencyCode: "EUR",
    qty: 1,
    ...overrides,
  };
}

describe("holdItemsFromCart", () => {
  it("maps a cart line to a hold line", () => {
    expect(holdItemsFromCart([item({ variantId: "v1", qty: 2 })])).toEqual([
      { variant_id: "v1", quantity: 2 },
    ]);
  });

  // A hold is keyed by (cart, variant) and its qty is set, not added, so two
  // lines of the same variant must be summed before the request goes out.
  it("sums lines that share a variant", () => {
    const items = [
      item({ productId: "p1", variantId: "v1", qty: 2 }),
      item({ productId: "p2", variantId: "v1", qty: 3 }),
    ];
    expect(holdItemsFromCart(items)).toEqual([{ variant_id: "v1", quantity: 5 }]);
  });

  it("drops lines with no variant or no quantity", () => {
    const items = [
      item({ variantId: "", qty: 2 }),
      item({ variantId: "v2", qty: 0 }),
      item({ variantId: "v3", qty: 1 }),
    ];
    expect(holdItemsFromCart(items)).toEqual([{ variant_id: "v3", quantity: 1 }]);
  });

  it("returns nothing for an empty cart", () => {
    expect(holdItemsFromCart([])).toEqual([]);
  });
});
