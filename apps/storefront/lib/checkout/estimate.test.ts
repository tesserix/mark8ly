import { expect, it } from "vitest";
import { checkoutEstimate } from "./estimate";

it("withholds the amount while tax still reflects the previous delivery service", () => {
  expect(checkoutEstimate(160.87, 12, 0, true)).toEqual({total:null, giftCardDeduction:0});
  expect(checkoutEstimate(160.87, 16.09, 0, false).total).toBeCloseTo(176.96);
  expect(checkoutEstimate(120, 16.09, 0, true).total).toBeNull();
  expect(checkoutEstimate(120, 12, 0, false).total).toBe(132);
  expect(checkoutEstimate(120, 12, 150, false)).toEqual({total:0, giftCardDeduction:132});
});

it("does not add GST/VAT that the prices already include (F153)", () => {
  // A$69.90 of candles + A$10 shipping; A$7.27 GST is inside, not on top.
  expect(checkoutEstimate(79.9, 7.27, 0, false, true).total).toBeCloseTo(79.9);
  expect(checkoutEstimate(79.9, 7.27, 0, false, false).total).toBeCloseTo(87.17);
  expect(checkoutEstimate(79.9, 7.27, 100, false, true)).toEqual({ total: 0, giftCardDeduction: 79.9 });
});
