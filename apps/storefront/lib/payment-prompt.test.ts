import { describe, expect, it } from "vitest";
import { cancelToastDescription, needsPaymentPrompt } from "./order-status";

describe("needsPaymentPrompt", () => {
  it.each([
    ["pending", true],
    ["failed", true],
    ["paid", false],
    ["captured", false],
    ["partially_refunded", false],
    ["refunded", false],
  ])("%s → %s", (status, want) => {
    expect(needsPaymentPrompt(status)).toBe(want);
  });
});

describe("cancelToastDescription", () => {
  it("mentions a refund only for a paid order", () => {
    expect(cancelToastDescription(true)).toMatch(/refund/);
    expect(cancelToastDescription(false)).toBe("You weren't charged for this order.");
  });
});
