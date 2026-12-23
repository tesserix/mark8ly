import { describe, expect, it } from "vitest";
import type { OrderTimelineEntry } from "@/lib/api/checkout-api";
import { deliverySteps, historyEvents, returnSteps } from "./order-progress";

const ev = (kind: string, occurred_at = "2026-12-22T13:00:00Z") => ({ kind, description: "", occurred_at }) as OrderTimelineEntry;
const states = (s: { state: string }[]) => s.map((x) => x.state).join(",");

describe("deliverySteps", () => {
  it("own courier delivered: all five done, out-for-delivery implied", () => {
    const s = deliverySteps([ev("created"), ev("payment_recorded"), ev("fulfilled"), ev("shipment_delivered"), ev("return_requested")]);
    expect(states(s)).toBe("done,done,done,done,done");
    expect(s[3]?.at).toBeUndefined();
  });
  it("in transit is the current step", () => {
    expect(states(deliverySteps([ev("created"), ev("payment_recorded"), ev("shipment_in_transit")]))).toBe("done,done,current,todo,todo");
  });
  it("unpaid shows awaiting payment", () => {
    const s = deliverySteps([ev("created")], true);
    expect(s[1]).toMatchObject({ label: "Awaiting payment", state: "warning" });
  });
  it("cancelled ends the tracker", () => {
    const s = deliverySteps([ev("created"), ev("payment_recorded"), ev("cancelled")]);
    expect(s.map((x) => x.label)).toEqual(["Order placed", "Confirmed", "Cancelled"]);
  });
  it("a delivery problem shows before the remaining steps", () => {
    const s = deliverySteps([ev("created"), ev("payment_recorded"), ev("shipment_in_transit"), ev("shipment_exception")]);
    expect(s[3]).toMatchObject({ label: "Delivery problem", state: "warning" });
  });
});

describe("returnSteps", () => {
  const base = { type: "return" as const, requested_at: "a" };
  it("refunded return is complete", () => {
    expect(states(returnSteps({ ...base, status: "refunded", approved_at: "b", received_at: "c", refunded_at: "d" }))).toBe("done,done,done,done");
  });
  it("approved return waits for the item", () => {
    expect(states(returnSteps({ ...base, status: "approved", approved_at: "b" }))).toBe("done,current,todo,todo");
  });
  it("a replacement has no refund step", () => {
    expect(returnSteps({ ...base, type: "replace", status: "received" }).map((s) => s.label)).toEqual(["Requested", "Approved", "Item received"]);
  });
});

describe("historyEvents", () => {
  it("drops the order-level refund row written with the return refund", () => {
    const t = "2026-12-23T00:47:19Z";
    expect(historyEvents([ev("refunded", t), ev("return_refunded", t)]).map((e) => e.kind)).toEqual(["return_refunded"]);
  });
});
