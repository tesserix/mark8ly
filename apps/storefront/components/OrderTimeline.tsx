"use client";

// Client-rendered order/shipment timeline. Renders the initial server
// payload, then polls GET /api/account/orders/:id/timeline every 5s
// while the tab is in the foreground so the customer sees "Out for
// delivery" → "Delivered" transitions the moment the marketplace-api
// sync loop (every 2 min) or the Delhivery webhook writes a new
// order_events row. On top of the timer we also re-pull on window
// focus / tab visibility change — many customers leave an order tab
// open for days, and the focus refresh catches them up instantly
// instead of waiting up to a full tick.

import { useEffect, useMemo, useRef, useState } from "react";
import { toast } from "@/lib/toast";
import { customerCarrier, trackingHref } from "@/lib/shipping-display";
import type { OrderShipment, OrderTimelineEntry } from "@/lib/api/checkout-api";
import { deliverySteps, historyEvents } from "@/lib/order-progress";
import { isOwnOrderActionRecent } from "@/lib/own-order-action";
import { StepList } from "@/components/StepList";

interface Props {
  orderId: string;
  initialShipment?: OrderShipment | null;
  initialTimeline: OrderTimelineEntry[];
  /** The order is unpaid: end the timeline on "Awaiting payment" until payment is recorded. */
  awaitingPayment?: boolean;
}

interface TimelineResponse {
  data: {
    shipment?: OrderShipment | null;
    delivery_update?: string;
    timeline: OrderTimelineEntry[];
  };
}

const POLL_MS = 5000;

type EventTone = "success" | "danger" | "warning" | "neutral";

// Semantic status per event kind, driving both the stepper circle/label
// styling and the "new event" toast tone below. Delivered/fulfilled and
// their return-flow equivalents (approved/refunded) all read as positive
// outcomes; exception/cancelled/rejected read as negative or cautionary.
function toneFor(kind: string): EventTone {
  if (
    kind === "shipment_delivered" ||
    kind === "fulfilled" ||
    kind === "return_approved" ||
    kind === "return_refunded"
  ) {
    return "success";
  }
  if (kind === "shipment_exception" || kind === "cancelled") {
    return "danger";
  }
  if (kind === "return_rejected" || kind === "awaiting_payment") {
    return "warning";
  }
  return "neutral";
}

function fmtDate(iso: string): string {
  if (!iso) return "";
  try {
    return new Date(iso).toLocaleString(undefined, {
      month: "short",
      day: "numeric",
      hour: "numeric",
      minute: "2-digit",
    });
  } catch {
    return iso;
  }
}

// Module-scope (not a per-render closure) so both the stepper labels and
// the "new event" toast title below can reuse the same humanized copy.
// The shopper's own return request already gets a confirmation from the form;
// a second toast for the same thing is noise. Everything the store does is announced.
export function announceEvent(kind: string): boolean {
  return kind !== "return_requested";
}

export function shortLabelFor(kind: string, description?: string): string {
  // A machine code ("return_rejected") is not copy: use the label below.
  const isCopy = !!description && !/^[a-z0-9_]+$/.test(description);
  if (isCopy && description!.length <= 28) {
    // Use the backend-provided copy when it fits on one line of a
    // stepper pill; fall back to a predictable short label otherwise.
    return description!.replace(/\.$/, "");
  }
  switch (kind) {
    case "order_placed":
      return "Placed";
    case "payment_recorded":
      return "Paid";
    case "status_changed":
    case "confirmed":
      return "Confirmed";
    case "fulfilled":
      return "Fulfilled";
    case "shipment_created":
      return "Label created";
    case "pickup_scheduled":
      return "Pickup scheduled";
    case "shipment_in_transit":
      return "In transit";
    case "shipment_out_for_delivery":
      return "Out for delivery";
    case "shipment_delivered":
      return "Delivered";
    case "shipment_exception":
      return "Exception";
    case "cancelled":
      return "Cancelled";
    // Return/refund lifecycle — previously fell through to the raw
    // snake_case kind (e.g. "return_requested") because these cases
    // didn't exist yet.
    case "return_requested":
      return "Return requested";
    case "return_approved":
      return "Return approved";
    case "return_received":
      return "Return received";
    case "return_refunded":
      return "Refund issued";
    case "return_rejected":
      return "Return declined";
    default:
      return kind.replace(/_/g, " ");
  }
}

export function OrderTimeline({ orderId, initialShipment, initialTimeline, awaitingPayment = false }: Props) {
  const [shipment, setShipment] = useState<OrderShipment | null>(initialShipment ?? null);
  const [deliveryUpdate, setDeliveryUpdate] = useState("");
  const [events, setEvents] = useState<OrderTimelineEntry[]>(initialTimeline);

  // Keep the latest seen kind so we can toast on new arrivals.
  const latestKey = useMemo(() => {
    const last = events[events.length - 1];
    return last ? `${last.kind}@${last.occurred_at}` : "";
  }, [events]);

  // pullRef holds the current pull() closure so the focus/visibility
  // handlers can invoke it without being redeclared every render — the
  // outer effect owns the interval lifecycle, the inner one only
  // wires listeners.
  const pullRef = useRef<(() => void) | null>(null);

  useEffect(() => {
    let stopped = false;
    let seenKey = latestKey;
    let intervalId: ReturnType<typeof setInterval> | null = null;
    let kickId: ReturnType<typeof setTimeout> | null = null;

    // The local timeline polls more often than the remote carrier.
    let nextCarrierCheck = 0;
    async function pull() {
      const checkCarrier = Date.now() >= nextCarrierCheck;
      if (checkCarrier) nextCarrierCheck = Date.now() + 60_000;
      try {
        const res = await fetch(`/api/orders/${orderId}/timeline${checkCarrier ? "?delivery=1" : ""}`, {
          cache: "no-store",
        });
        if (!res.ok) return;
        const body = (await res.json()) as TimelineResponse;
        const nextTimeline = body.data.timeline ?? [];
        const nextShipment = body.data.shipment ?? null;
        if (stopped) return;

        if (checkCarrier) setDeliveryUpdate(body.data.delivery_update ?? "");
        const nextLast = nextTimeline[nextTimeline.length - 1];
        const nextKey = nextLast ? `${nextLast.kind}@${nextLast.occurred_at}` : "";
        if (nextKey !== seenKey) {
          // A new event arrived since the last poll — pop a toast.
          if (nextLast && seenKey !== "" && announceEvent(nextLast.kind) && !isOwnOrderActionRecent()) {
            const tone = toneFor(nextLast.kind);
            toast({
              title: shortLabelFor(nextLast.kind, nextLast.description),
              tone:
                tone === "success"
                  ? "success"
                  : tone === "danger"
                    ? "error"
                    : tone === "warning"
                      ? "warn"
                      : "info",
            });
          }
          seenKey = nextKey;
          setEvents(nextTimeline);
        }
        setShipment(nextShipment);
      } catch {
        // Transient network error — next tick will retry.
      }
    }
    pullRef.current = pull;

    function startPolling() {
      if (intervalId !== null) return;
      intervalId = setInterval(pull, POLL_MS);
    }
    function stopPolling() {
      if (intervalId === null) return;
      clearInterval(intervalId);
      intervalId = null;
    }

    // Prime once after mount so a tab reopened hours later catches up fast.
    kickId = setTimeout(pull, 750);

    // Only poll while the tab is visible — no point hitting the API
    // every 5s for a tab the user has backgrounded. Focus/visibility
    // listener re-pulls once on resume to catch up, then resumes the
    // interval. Covers the iOS Safari suspended-tab edge case too.
    if (document.visibilityState === "visible") startPolling();

    const onVisibilityOrFocus = () => {
      if (document.visibilityState === "visible") {
        void pull();
        startPolling();
      } else {
        stopPolling();
      }
    };
    window.addEventListener("focus", onVisibilityOrFocus);
    document.addEventListener("visibilitychange", onVisibilityOrFocus);

    return () => {
      stopped = true;
      stopPolling();
      if (kickId !== null) clearTimeout(kickId);
      window.removeEventListener("focus", onVisibilityOrFocus);
      document.removeEventListener("visibilitychange", onVisibilityOrFocus);
    };
  }, [orderId, latestKey]);

  // Last event is the "current" step — every event before it is done,
  // every event after (there are none until a new one arrives) is
  // future. Terminal states (delivered / exception / cancelled) still
  // render as the current step so the operator sees the final state
  // explicitly instead of a quiet green-on-green chain.
  // An unpaid order is placed but not under way: show the payment step as the latest.
  const shown: OrderTimelineEntry[] =
    awaitingPayment && !events.some((e) => e.kind === "payment_recorded" || e.kind === "cancelled")
      ? [...events, { kind: "awaiting_payment", description: "Awaiting payment", occurred_at: "" } as OrderTimelineEntry]
      : events;
  const lastIdx = shown.length - 1;

  return (
    <section aria-labelledby="timeline-heading" className="mt-8">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h2
          id="timeline-heading"
          className="text-sm font-semibold uppercase tracking-[0.12em] text-[color:var(--storefront-text,var(--ink-900))] opacity-60"
        >
          Delivery
        </h2>
        {(() => {
          const last = shown[lastIdx];
          if (!last) return null;
          return (
            <p className="text-xs text-[color:var(--storefront-text,var(--ink-900))] opacity-60">
              Latest: {shortLabelFor(last.kind, last.description)}
              {last.occurred_at && ` · ${fmtDate(last.occurred_at)}`}
            </p>
          );
        })()}
      </div>
      {deliveryUpdate && (
        <div className="mt-4 rounded-lg border border-current/15 p-4 text-sm" role="status">
          <p className="text-xs opacity-70">Delivery update</p>
          <p className="mt-1 font-medium">{deliveryUpdate}</p>
          {deliveryUpdate === "Label created" && <p className="mt-1 opacity-70">Waiting for the courier to collect your parcel.</p>}
        </div>
      )}

      {shipment && (
        <div className="mt-3 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-[color:var(--storefront-text,var(--ink-900))] opacity-70">
          <span className="font-medium uppercase tracking-wider">
            {customerCarrier(shipment.carrier)}
          </span>
          {shipment.tracking_number && (
            <span>
              Tracking:{" "}
              <span className="font-mono tracking-tight text-[color:var(--storefront-text,var(--ink-900))]">
                {trackingHref(shipment) ? (
                  <a
                    href={trackingHref(shipment)!}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="underline underline-offset-2"
                  >
                    {shipment.tracking_number}
                  </a>
                ) : (
                  shipment.tracking_number
                )}
              </span>
            </span>
          )}
          <span role="status">Status: {shipment.status.charAt(0).toUpperCase() + shipment.status.slice(1).replaceAll("_", " ")}</span>
          {shipment.estimated_delivery && (
            <span>ETA: {fmtDate(shipment.estimated_delivery)}</span>
          )}
        </div>
      )}

      {shown.length === 0 ? (
        <p className="mt-4 text-sm text-[color:var(--storefront-text,var(--ink-900))] opacity-60">
          We&apos;ll post updates here the moment your order is on the way.
        </p>
      ) : (
        <>
          <StepList steps={deliverySteps(events, awaitingPayment)} />
          <details className="group mt-4">
            <summary className="cursor-pointer text-xs font-medium text-[color:var(--storefront-text,var(--ink-900))] opacity-70 hover:opacity-100">
              View full history
            </summary>
            <ol className="mt-3 space-y-2 border-l border-[color:var(--storefront-text,var(--ink-900))]/15 pl-4" role="list">
              {historyEvents(shown).map((e, i) => (
                <li key={`${e.kind}-${e.occurred_at}-${i}`} className="flex flex-wrap items-baseline justify-between gap-x-4 text-sm">
                  <span className={toneFor(e.kind) === "warning" ? "text-[color:var(--storefront-warning)]" : "text-[color:var(--storefront-text,var(--ink-900))]/80"}>
                    {shortLabelFor(e.kind, e.description)}
                  </span>
                  {e.occurred_at && (
                    <span className="text-xs tabular-nums text-[color:var(--storefront-text,var(--ink-900))]/55">{fmtDate(e.occurred_at)}</span>
                  )}
                </li>
              ))}
            </ol>
          </details>
        </>
      )}
    </section>
  );
}
