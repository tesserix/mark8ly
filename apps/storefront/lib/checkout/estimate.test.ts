import { expect, it } from "vitest";
import { checkoutEstimate } from "./estimate";

it("withholds the amount while tax still reflects the previous delivery service", () => {
  expect(checkoutEstimate(160.87, 12, 0, true)).toEqual({total:null, giftCardDeduction:0});
  expect(checkoutEstimate(160.87, 16.09, 0, false).total).toBeCloseTo(176.96);
  expect(checkoutEstimate(120, 16.09, 0, true).total).toBeNull();
  expect(checkoutEstimate(120, 12, 0, false).total).toBe(132);
  expect(checkoutEstimate(120, 12, 150, false)).toEqual({total:0, giftCardDeduction:132});
});
