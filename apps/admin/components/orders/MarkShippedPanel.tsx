"use client";

// Own-delivery shipping panel: Mark as shipped opens a form where the seller
// picks a saved courier and pastes a tracking number; only Save ships.
// Carrier orders use ShippingLabelPanel instead.

import Link from "next/link";
import { useEffect, useState, useTransition } from "react";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@tesserix/web";

import {
  markShippedAction,
  updateTrackingAction,
  updateShipmentStatusAction,
} from "@/app/(admin)/orders/[id]/shipping-actions";
import type { Courier } from "@/lib/api/delivery-api";
import type { ShipmentResponse } from "@/lib/api/shipping-api";

interface Props {
  storeId: string;
  orderId: string;
  orderStatus: string;
  couriers: Courier[];
  initialShipment: ShipmentResponse | null;
  /** The delivery option the buyer chose at checkout. */
  optionName?: string;
  optionEstimate?: string;
  /** Couriers live in Settings → Shipping, which only the owner or an admin can change. */
  canManageCouriers?: boolean;
}

const ACTIONABLE_STATUSES = new Set(["pending", "confirmed", "fulfilled"]);
const inputCls =
  "rounded-md border border-border-subtle bg-transparent px-3 py-2 text-sm text-foreground";
const btnCls =
  "inline-flex w-fit items-center rounded-md border border-[color:var(--ink-900)]/40 px-4 py-2 text-sm text-[color:var(--ink-900)] transition-colors hover:border-[color:var(--moss-700)] hover:text-[color:var(--moss-700)] disabled:opacity-50";

const lastKey = (storeId: string) => `m8.lastCourier.${storeId}`;

function readLast(storeId: string): string | null {
  try {
    return window.localStorage.getItem(lastKey(storeId));
  } catch {
    return null;
  }
}

function writeLast(storeId: string, id: string) {
  try {
    window.localStorage.setItem(lastKey(storeId), id);
  } catch {
    /* per-viewer convenience only */
  }
}

export function MarkShippedPanel({
  storeId,
  orderId,
  orderStatus,
  couriers,
  initialShipment,
  optionName,
  optionEstimate,
  canManageCouriers = true,
}: Props) {
  const [shipment, setShipment] = useState(
    // A cancelled shipment no longer counts: the backend allows shipping again.
    initialShipment?.status === "cancelled" ? null : initialShipment,
  );
  const [courierId, setCourierId] = useState(couriers[0]?.id ?? "");
  const [tracking, setTracking] = useState("");
  // Shipping form open: a first shipment, or editing the existing one's tracking.
  const [editing, setEditing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [pending, startTransition] = useTransition();

  // localStorage is client-only, so apply the remembered courier after mount.
  useEffect(() => {
    const last = readLast(storeId);
    if (last && couriers.some((c) => c.id === last)) setCourierId(last);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once per store; re-running would clobber a mid-edit choice
  }, [storeId]);

  if (!shipment && !ACTIONABLE_STATUSES.has(orderStatus)) return null;

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    if (pending) return;
    setError(null);
    startTransition(async () => {
      const r = shipment
        ? await updateTrackingAction(storeId, orderId, shipment.id, {
            trackingNumber: tracking,
            courierId,
          })
        : await markShippedAction(storeId, orderId, {
            courierId,
            trackingNumber: tracking,
          });
      if (!r.ok || !r.data) {
        setError(r.error?.message ?? "Something went wrong.");
        return;
      }
      writeLast(storeId, courierId);
      setShipment(r.data);
      setEditing(false);
    });
  };

  const courierSelect = (
    <div className="flex flex-col gap-1 text-sm">
      <span id="ship-courier-label">Courier</span>
      <Select value={courierId} onValueChange={setCourierId}>
        <SelectTrigger aria-labelledby="ship-courier-label" className="w-full">
          <SelectValue placeholder="Choose a courier" />
        </SelectTrigger>
        <SelectContent>
          {couriers.map((c) => (
            <SelectItem key={c.id} value={c.id}>
              {c.name}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  );

  const trackingInput = (
    <label className="flex flex-col gap-1 text-sm">
      Tracking number
      <input
        className={inputCls}
        value={tracking}
        maxLength={100}
        onChange={(e) => setTracking(e.target.value)}
      />
    </label>
  );

  const errorEl = error ? (
    <p role="alert" className="text-xs text-[color:var(--danger)]">
      {error}
    </p>
  ) : null;

  const recordStatus = (status: "in_transit" | "delivered") => {
    setError(null);
    startTransition(async () => {
      const result = await updateShipmentStatusAction(
        storeId,
        orderId,
        shipment!.id,
        { status },
      );
      if (!result.ok || !result.data) {
        setError(result.error?.message ?? "Could not update delivery status.");
        return;
      }
      setShipment(result.data);
    });
  };
  const manualShipment = shipment?.provider === "own";
  let body;
  if (shipment && !editing) {
    const url = shipment.tracking_url?.startsWith("https://")
      ? shipment.tracking_url
      : null;
    body = (
      <>
        <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-2 text-sm">
          <dt className="text-foreground-tertiary">Courier</dt>
          <dd>
            {shipment.courier_name ??
              (manualShipment ? "Own delivery" : "Previously booked shipment")}
          </dd>
          <dt className="text-foreground-tertiary">Tracking</dt>
          <dd className="font-mono">
            {url ? (
              <a
                href={url}
                target="_blank"
                rel="noopener noreferrer"
                className="underline"
              >
                {shipment.tracking_number}
              </a>
            ) : (
              shipment.tracking_number || "None"
            )}
          </dd>
        </dl>
        {manualShipment && (
          <button
            type="button"
            className={btnCls}
            onClick={() => {
              setTracking(shipment.tracking_number);
              setCourierId(shipment.courier_id ?? courierId);
              setError(null);
              setEditing(true);
            }}
          >
            Edit tracking
          </button>
        )}
        {["pending", "created"].includes(shipment.status) && (
          <button
            type="button"
            className={btnCls}
            disabled={pending}
            onClick={() => recordStatus("in_transit")}
          >
            Mark as shipped
          </button>
        )}
        <p role="status">
          {shipment.status === "delivered"
            ? "Delivered"
            : ["pending", "created"].includes(shipment.status)
              ? "Awaiting dispatch"
              : "Shipped"}
        </p>
        {["in_transit", "out_for_delivery"].includes(shipment.status) && (
          <button
            type="button"
            className={btnCls}
            disabled={pending}
            onClick={() => recordStatus("delivered")}
          >
            Mark delivered
          </button>
        )}
        {errorEl}
        {!manualShipment && (
          <p className="text-sm">
            This shipment was booked previously. Manage delivery with your
            courier directly.
          </p>
        )}
      </>
    );
  } else if (!shipment && couriers.length === 0 && !canManageCouriers) {
    body = (
      <p className="text-sm text-foreground-tertiary">
        No couriers are set up yet. Ask the store owner or an admin to add one in Settings →
        Shipping.
      </p>
    );
  } else if (!shipment && couriers.length === 0) {
    body = (
      <p className="text-sm text-foreground-tertiary">
        Add a courier in{" "}
        <Link href="/settings/shipping" className="underline">
          Settings → Shipping
        </Link>{" "}
        to mark this order shipped.
      </p>
    );
  } else if (editing) {
    body = (
      <form onSubmit={submit} className="flex flex-col gap-3">
        {courierSelect}
        {trackingInput}
        {errorEl}
        <div className="flex gap-2">
          {/* Tracking is optional when first shipping, but an edit must keep a number. */}
          <button
            type="submit"
            className={btnCls}
            disabled={pending || (!!shipment && !tracking.trim())}
          >
            Save
          </button>
          <button
            type="button"
            className={btnCls}
            onClick={() => setEditing(false)}
          >
            Cancel
          </button>
        </div>
      </form>
    );
  } else {
    body = (
      <button
        type="button"
        className={btnCls}
        onClick={() => {
          setError(null);
          setEditing(true);
        }}
      >
        Mark as shipped
      </button>
    );
  }

  return (
    <section aria-labelledby="shipping-heading" className="flex flex-col gap-4">
      <h2
        id="shipping-heading"
        className="text-xs font-semibold uppercase tracking-[0.16em] text-foreground-tertiary"
      >
        Shipping
      </h2>
      <p className="text-sm text-foreground-secondary">
        Arrange delivery with your courier and keep tracking up to date here.
      </p>
      {optionName ? (
        <p className="text-sm">
          Buyer chose: {optionName}
          {optionEstimate ? ` (${optionEstimate})` : ""}
        </p>
      ) : null}
      {body}
    </section>
  );
}
