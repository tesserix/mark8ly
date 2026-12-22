import { describe, expect, it } from "vitest";
import { customerOrderStatus } from "./order-status";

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
