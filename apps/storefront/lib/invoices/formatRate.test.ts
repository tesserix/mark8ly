import { describe, expect, it } from "vitest";

import { formatCurrency, formatRate } from "./InvoicePdf";

describe("formatRate", () => {
  it.each([
    ["0.18", "18%"],
    ["0.0825", "8.25%"],
    ["0.04875", "4.875%"],
    ["0.07", "7%"],
    ["0", "0%"],
    ["n/a", "n/a"],
  ])("%s -> %s", (rate, want) => expect(formatRate(rate)).toBe(want));
});

describe("formatCurrency", () => {
  it("prints the code when the PDF font cannot draw the symbol", () => {
    expect(formatCurrency("899", "INR")).toBe("INR 899.00");
  });
  it("keeps symbols the built-in font draws", () => {
    expect(formatCurrency("12.5", "USD")).toBe("$12.50");
    expect(formatCurrency("12.5", "EUR")).toBe("€12.50");
    expect(formatCurrency("12.5", "GBP")).toBe("£12.50");
  });
});
