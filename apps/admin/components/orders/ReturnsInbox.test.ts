import { describe, expect, it } from "vitest";
import { suggestedRefund } from "./ReturnsInbox";
import type { AdminReturn } from "@/lib/api/marketplace-api";

describe("suggestedRefund", () => {
  it("is what the buyer paid for the returned items", () => {
    const rma = { items: [{ unit_price: "899.00", quantity: 1 }, { unit_price: "50.50", quantity: 2 }] } as unknown as AdminReturn;
    expect(suggestedRefund(rma)).toBe("1000.00");
  });
  it("is empty when prices are unknown", () => {
    expect(suggestedRefund({ items: [{ quantity: 1 }] } as unknown as AdminReturn)).toBe("");
  });
  it("prefers the server's figure, which includes GST", () => {
    const rma = { suggested_refund: "1060.82", items: [{ quantity: 1, unit_price: "899.00" }] } as unknown as AdminReturn;
    expect(suggestedRefund(rma)).toBe("1060.82");
  });
});
