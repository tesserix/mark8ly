import { expect, it } from "vitest";

import { taxRowLabel } from "./tax-label";

it("names the included tax by the order's currency, and leaves exclusive as Tax", () => {
  expect(taxRowLabel(true, "AUD")).toBe("Includes GST");
  expect(taxRowLabel(true, "nzd")).toBe("Includes GST");
  expect(taxRowLabel(true, "GBP")).toBe("Includes VAT");
  expect(taxRowLabel(true, "EUR")).toBe("Includes VAT");
  expect(taxRowLabel(true, "THB")).toBe("Includes tax");
  expect(taxRowLabel(false, "AUD")).toBe("Tax");
  expect(taxRowLabel(undefined, "INR")).toBe("Tax");
});
