"use client";

import { useEffect, useState } from "react";
import { fetchOrderingStatus } from "@/lib/api/checkout-api";

export const ORDERS_PAUSED_MESSAGE =
  "We can't take orders right now because of a technical glitch. The store's support team is working to fix it as soon as possible. Your cart is saved, so please check back shortly. You will not be charged.";

/** False only once the store is known to have paused ordering. */
export function useOrdersAccepting(storeSlug: string): boolean {
  const [accepting, setAccepting] = useState(true);
  useEffect(() => {
    let cancelled = false;
    fetchOrderingStatus(storeSlug).then((ok) => {
      if (!cancelled) setAccepting(ok);
    });
    return () => {
      cancelled = true;
    };
  }, [storeSlug]);
  return accepting;
}

export function OrdersPausedNotice() {
  return (
    <div
      role="alert"
      className="mt-6 rounded-md border border-[color:var(--danger,#9b2c2c)] bg-[color:var(--danger,#9b2c2c)]/10 px-4 py-3 text-sm text-[color:var(--storefront-text,var(--ink-900))]"
    >
      <p className="font-semibold">Ordering is temporarily unavailable</p>
      <p className="mt-1">{ORDERS_PAUSED_MESSAGE}</p>
    </div>
  );
}
