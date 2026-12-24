import { describe, expect, it } from "vitest";

import { priceTaxHint, taxRowLabel } from "./tax-label";

it("names the included tax by the order's currency, and leaves exclusive as Tax", () => {
  expect(taxRowLabel(true, "AUD")).toBe("Includes GST");
  expect(taxRowLabel(true, "nzd")).toBe("Includes GST");
  expect(taxRowLabel(true, "GBP")).toBe("Includes VAT");
  expect(taxRowLabel(true, "EUR")).toBe("Includes VAT");
  expect(taxRowLabel(true, "THB")).toBe("Includes tax");
  expect(taxRowLabel(false, "AUD")).toBe("Tax");
  expect(taxRowLabel(undefined, "INR")).toBe("Tax");
});

describe("priceTaxHint", () => {
  it("tells tax-inclusive stores to enter the price with GST/VAT", () => {
    expect(priceTaxHint("AUD")).toBe("Include GST. This is the price shoppers pay.");
    expect(priceTaxHint("eur")).toBe("Include VAT. This is the price shoppers pay.");
  });
  it("says nothing where tax is added at checkout", () => {
    for (const c of ["USD", "CAD", "INR", "SGD"]) expect(priceTaxHint(c)).toBeUndefined();
  });
});
