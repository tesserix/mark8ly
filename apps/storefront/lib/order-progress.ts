import type { OrderTimelineEntry } from "@/lib/api/checkout-api";

export type StepState = "done" | "current" | "todo" | "warning" | "danger";
export interface Step {
  label: string;
  at?: string;
  state: StepState;
}

const MILESTONES: { label: string; kinds: string[] }[] = [
  { label: "Order placed", kinds: ["created", "order_placed"] },
  { label: "Confirmed", kinds: ["payment_recorded", "status_changed", "confirmed"] },
  { label: "Shipped", kinds: ["fulfilled", "shipment_created", "pickup_scheduled", "shipment_in_transit"] },
  { label: "Out for delivery", kinds: ["shipment_out_for_delivery"] },
  { label: "Delivered", kinds: ["shipment_delivered"] },
];

/** The delivery tracker: five fixed steps, ended early by a cancellation or a delivery problem. */
export function deliverySteps(events: OrderTimelineEntry[], awaitingPayment = false): Step[] {
  const firstAt = (kinds: string[]) => events.find((e) => kinds.includes(e.kind))?.occurred_at;
  const reached = MILESTONES.map((m) => firstAt(m.kinds));
  // A later step implies the earlier ones (own couriers skip "out for delivery").
  let last = -1;
  reached.forEach((at, i) => {
    if (at) last = i;
  });
  const steps: Step[] = MILESTONES.map((m, i) => ({
    label: m.label,
    at: reached[i],
    state: i <= last ? "done" : "todo",
  }));
  if (awaitingPayment && !reached[1]) {
    steps[1] = { label: "Awaiting payment", state: "warning" };
    return steps;
  }
  const cancelled = events.find((e) => e.kind === "cancelled");
  if (cancelled) {
    return [...steps.slice(0, last + 1), { label: "Cancelled", at: cancelled.occurred_at, state: "danger" }];
  }
  const problem = [...events].reverse().find((e) => e.kind === "shipment_exception");
  if (problem && !reached[4]) {
    steps.splice(last + 1, 0, { label: "Delivery problem", at: problem.occurred_at, state: "warning" });
    return steps;
  }
  const cur = steps[last];
  if (cur && last < steps.length - 1) cur.state = "current";
  return steps;
}

export interface ReturnLike {
  type: "return" | "replace";
  status: string;
  requested_at: string;
  approved_at?: string;
  received_at?: string;
  refunded_at?: string;
}

/** One return's progress: requested, approved, received, then refunded (returns only). */
export function returnSteps(r: ReturnLike): Step[] {
  const order = ["requested", "approved", "received", "refunded"];
  const reachedIdx = order.indexOf(r.status);
  const rows: [string, string | undefined][] = [
    ["Requested", r.requested_at],
    ["Approved", r.approved_at],
    ["Item received", r.received_at],
  ];
  if (r.type === "return") rows.push(["Refunded", r.refunded_at]);
  return rows.map(([label, at], i) => ({
    label,
    at,
    state: i < reachedIdx || (i === reachedIdx && i === rows.length - 1) ? "done" : i === reachedIdx ? "current" : "todo",
  }));
}

/** The full event list without the duplicate rows the backend writes at the same instant. */
export function historyEvents(events: OrderTimelineEntry[]): OrderTimelineEntry[] {
  return events.filter(
    (e) => !(e.kind === "refunded" && events.some((o) => o.kind === "return_refunded" && o.occurred_at === e.occurred_at)),
  );
}
