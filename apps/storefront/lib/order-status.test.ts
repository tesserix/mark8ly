import { describe, expect, it } from "vitest";
import { customerOrderStatus, isJustPlaced } from "./order-status";

describe("customerOrderStatus", () => {
  it.each([
    ["confirmed", "paid", "delivered", "Delivered"],
    ["confirmed", "paid", "in_transit", "On its way"],
    ["confirmed", "paid", null, "Confirmed"],
    ["pending", "pending", null, "Awaiting payment"],
    ["cancelled", "refunded", null, "Cancelled"],
    ["confirmed", "refunded", "delivered", "Refunded"],
  ])("%s / %s / %s → %s", (status, payment, shipment, want) => {
    expect(customerOrderStatus(status, payment, shipment).text).toBe(want);
  });
});

describe("isJustPlaced", () => {
  it.each([
    ["confirmed", "paid", null, true],
    ["pending", "pending", null, true],
    ["confirmed", "paid", "in_transit", false],
    ["confirmed", "paid", "delivered", false],
    ["confirmed", "partially_refunded", "delivered", false],
    ["cancelled", "refunded", null, false],
  ])("%s / %s / %s → %s", (status, payment, shipment, want) => {
    expect(isJustPlaced(status, payment, shipment)).toBe(want);
  });
});
