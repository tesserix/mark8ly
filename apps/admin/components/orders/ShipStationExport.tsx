"use client";

import { useState, useTransition } from "react";
import { exportStationOrder } from "@/app/(admin)/orders/[id]/actions";
import type { StationOrder } from "@/lib/api/shipping-api";

export function ShipStationExport({ storeId, orderId }: { storeId: string; orderId: string }) {
  const [result, setResult] = useState<StationOrder | null>(null);
  const [failed, setFailed] = useState(false);
  const [pending, start] = useTransition();

  function send() {
    start(async () => {
      setFailed(false);
      setResult(null);
      try {
        const order = await exportStationOrder(storeId, orderId);
        setResult(order);
        setFailed(!order);
      } catch {
        setFailed(true);
      }
    });
  }

  return (
    <section className="mb-6 space-y-2 text-sm">
      <p>Send the items, payment total and delivery details to ShipStation. This won’t buy postage or mark the order shipped.</p>
      <button type="button" disabled={pending} onClick={send}
        className="rounded-md border border-border-subtle px-4 py-2 font-medium disabled:opacity-50">
        {pending ? "Checking ShipStation…" : result ? "Check or resend order" : "Send paid order to ShipStation"}
      </button>
      {failed && <p role="alert">Couldn’t confirm the export. Check ShipStation for this order number before retrying.</p>}
      {result && <p role="status">{result.shipment_number} · {result.shipment_id} · {result.shipment_status}</p>}
    </section>
  );
}
