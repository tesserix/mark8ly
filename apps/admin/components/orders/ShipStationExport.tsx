"use client";

import { useEffect, useRef, useState, useTransition } from "react";
import { exportStationOrder } from "@/app/(admin)/orders/[id]/actions";
import type { StationOrder } from "@/lib/api/shipping-api";

export function ShipStationExport({ storeId, orderId, easyship = false, readOnly = false }: { storeId: string; orderId: string; easyship?: boolean; readOnly?: boolean }) {
  const [result, setResult] = useState<StationOrder | null>(null);
  const [error, setError] = useState<string | null>(null);
  const provider = easyship ? "Easyship" : "ShipStation";
  const unconfirmed = `Couldn’t confirm the export. Check ${provider} for ${easyship ? "M8-" + orderId : "this order number"} before retrying.`;
  const [pending, start] = useTransition();

  const request = useRef(0);
  useEffect(() => {
    if (!easyship || pending) return;
    let stopped = false;
    async function refresh() {
      if (document.visibilityState === "hidden") return;
      const seq = ++request.current;
      try {
        const latest = await exportStationOrder(storeId, orderId, true, "lookup");
        if (stopped || seq !== request.current) return;
        if (latest && !("restricted" in latest)) {
          setResult(latest);
          setError(null);
        } else {
          setError("Easyship update unavailable. Check your shipping settings.");
        }
      } catch {
        if (!stopped && seq === request.current) setError("Easyship update unavailable.");
      }
    }
    const first = request.current === 0 ? setTimeout(refresh, 1000) : undefined;
    const timer = setInterval(refresh, 60_000);
    return () => {
      stopped = true;
      clearTimeout(first);
      clearInterval(timer);
    };
  }, [easyship, storeId, orderId, pending]);

  function send(lookup = false) {
    request.current++;
    const failure = lookup ? "Could not check Easyship. No shipment was sent." : unconfirmed;
    start(async () => {
      setError(null);
      if (!lookup) setResult(null);
      try {
        const order = lookup
          ? await exportStationOrder(storeId, orderId, true, "lookup")
          : easyship
            ? await exportStationOrder(storeId, orderId, true)
            : await exportStationOrder(storeId, orderId);
        if (!order) setError(failure);
        else if ("restricted" in order) setError("Your ShipStation plan does not include order export. Check API access in ShipStation.");
        else setResult(order);
      } catch {
        setError(failure);
      }
    });
  }

  return (
    <section className="mb-6 space-y-2 text-sm">
      {readOnly ? <p>Easyship delivery update</p> : easyship ? (
        <p>Send the items and delivery details to Easyship without buying postage. Review the service, package and customs details in Easyship before buying a label. Record tracking below after dispatch.</p>
      ) : <p>Send the items, payment total and delivery details to ShipStation. This won’t buy postage or mark the order shipped.</p>}
      {easyship && !result && (
        <p className="break-words">
          Easyship order reference <code>M8-{orderId}</code>. If you already sent this order, look up the reference in Easyship before retrying.
        </p>
      )}
      {easyship && (
        <button type="button" disabled={pending} onClick={() => send(true)}
          className="mr-2 rounded-md border border-border-subtle px-4 py-2 font-medium disabled:opacity-50">
          {pending ? "Checking Easyship…" : "Check Easyship status"}
        </button>
      )}
      {!readOnly && (!easyship || !result?.shipment_id) && <button type="button" disabled={pending} onClick={() => send()}
        className="rounded-md border border-border-subtle px-4 py-2 font-medium disabled:opacity-50">
        {pending ? `Checking ${provider}…` : result && !easyship ? "Check or resend order" : `Send paid order to ${provider}`}
      </button>}
      {error && <p role="alert">{error}</p>}
      {result && <p role="status">{result.shipment_number} {result.shipment_id && <>· {result.shipment_id}</>} · {result.shipment_status}</p>}
    </section>
  );
}
