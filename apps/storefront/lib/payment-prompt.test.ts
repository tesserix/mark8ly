import { describe, expect, it } from "vitest";
import { needsPaymentPrompt } from "./order-status";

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
