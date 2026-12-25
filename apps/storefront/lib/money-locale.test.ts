import { describe, expect, it } from "vitest";
import { moneyLocale } from "./money-locale";

const fmt = (n: number, c: string) => new Intl.NumberFormat(moneyLocale(c), { style: "currency", currency: c }).format(n);

describe("moneyLocale", () => {
  it("formats each store currency the same way everywhere", () => {
    expect(fmt(32, "USD")).toBe("$32.00");
    expect(fmt(34.95, "AUD")).toBe("A$34.95");
    expect(fmt(10, "NZD")).toBe("NZ$10.00");
    expect(fmt(10, "CAD")).toBe("CA$10.00");
    expect(fmt(1798, "INR")).toBe("₹1,798.00");
    expect(fmt(5, "GBP")).toBe("£5.00");
  });
});
