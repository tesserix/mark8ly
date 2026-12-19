"use client";

import { useState, useTransition } from "react";
import { exportStationOrder } from "@/app/(admin)/orders/[id]/actions";
import type { StationOrder } from "@/lib/api/shipping-api";

export function ShipStationExport({ storeId, orderId, easyship = false }: { storeId: string; orderId: string; easyship?: boolean }) {
  const [result, setResult] = useState<StationOrder | null>(null);
  const [error, setError] = useState<string | null>(null);
  const provider = easyship ? "Easyship" : "ShipStation";
  const unconfirmed = `Couldn’t confirm the export. Check ${provider} for ${easyship ? "M8-" + orderId : "this order number"} before retrying.`;
  const [pending, start] = useTransition();

  function send() {
    start(async () => {
      setError(null);
      setResult(null);
      try {
        const order = easyship ? await exportStationOrder(storeId, orderId, true) : await exportStationOrder(storeId, orderId);
        if (!order) setError(unconfirmed);
        else if ("restricted" in order) setError("Your ShipStation plan does not include order export. Check API access in ShipStation.");
        else setResult(order);
      } catch {
        setError(unconfirmed);
      }
    });
  }

  return (
    <section className="mb-6 space-y-2 text-sm">
      {easyship ? (
        <p>Send the items and delivery details to Easyship without buying postage. Review the service, package and customs details in Easyship before buying a label. Record tracking below after dispatch.</p>
      ) : <p>Send the items, payment total and delivery details to ShipStation. This won’t buy postage or mark the order shipped.</p>}
      {easyship && !result && (
        <p className="break-words">
          Easyship order reference <code>M8-{orderId}</code>. If you already sent this order, look up the reference in Easyship before retrying.
        </p>
      )}
      <button type="button" disabled={pending} onClick={send}
        className="rounded-md border border-border-subtle px-4 py-2 font-medium disabled:opacity-50">
        {pending ? `Checking ${provider}…` : result ? "Check or resend order" : `Send paid order to ${provider}`}
      </button>
      {error && <p role="alert">{error}</p>}
      {result && <p role="status">{result.shipment_number} · {result.shipment_id} · {result.shipment_status}</p>}
    </section>
  );
}
