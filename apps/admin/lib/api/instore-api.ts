// marketplace-api calls for the in-store sale screen (#1105). Server-only:
// MARKETPLACE_API_URL is in-cluster, so the sale screen reaches these
// through the server actions in app/(admin)/sell/actions.ts.

import {
  MARKETPLACE_API_URL,
  type MutationResult,
  type SessionHeaders,
  commonHeaders,
  parseMutationError,
} from "./marketplace-api";

export interface InStoreVariant {
  id: string;
  option_summary?: string;
  price: string;
  currency_code: string;
  available: number;
  inventory_policy: "deny" | "continue" | string;
}

export interface InStoreProduct {
  id: string;
  title: string;
  image_url?: string;
  variants: InStoreVariant[];
}

export interface InStoreSaleLine {
  variant_id?: string;
  custom_title?: string;
  custom_price?: string;
  quantity: number;
}

export interface InStoreQuoteBody {
  lines: InStoreSaleLine[];
  discount?: string;
}

export interface InStoreSaleBody extends InStoreQuoteBody {
  idempotency_key: string;
  payment_method: string;
  payment_method_label?: string;
  cash_tendered?: string;
  note?: string;
  customer_email?: string;
  expected_total: string;
}

export interface InStoreQuote {
  subtotal: string;
  tax_total: string;
  tax_inclusive?: boolean; // tax_total is inside grand_total, not added (F153)
  discount_total: string;
  grand_total: string;
  currency_code: string;
}

// "unreachable" means the outcome is unknown (no answer, or a 5xx): the
// sale may have been recorded, so the caller retries with the same key.
// "rejected" is any other 4xx: definitely not recorded.
export type SaleResult =
  | { ok: true; orderId: string; orderNumber: string; grandTotal: string; reused: boolean }
  | { ok: false; kind: "out_of_stock"; variantId: string }
  | { ok: false; kind: "total_changed"; grandTotal: string }
  | { ok: false; kind: "rejected"; message: string }
  | { ok: false; kind: "unreachable" };

const base = (storeId: string) => `${MARKETPLACE_API_URL}/api/v1/admin/stores/${storeId}/in-store`;

export async function getInStoreCatalog(storeId: string, session: SessionHeaders): Promise<InStoreProduct[]> {
  const res = await fetch(`${base(storeId)}/catalog`, { cache: "no-store", headers: commonHeaders(session) });
  if (!res.ok) return [];
  const body = (await res.json()) as { data?: InStoreProduct[] } | InStoreProduct[];
  return Array.isArray(body) ? body : (body.data ?? []);
}

// What the sale screen may offer this caller. Fails closed: no discounts if
// the server can't be asked (it would refuse them anyway).
export async function getInStorePermissions(
  storeId: string,
  session: SessionHeaders,
): Promise<{ canDiscount: boolean; enabled: boolean }> {
  try {
    const res = await fetch(`${base(storeId)}/permissions`, { cache: "no-store", headers: commonHeaders(session) });
    if (!res.ok) return { canDiscount: false, enabled: false };
    const body = (await res.json()) as { can_discount?: boolean; enabled?: boolean };
    return { canDiscount: body.can_discount === true, enabled: body.enabled === true };
  } catch {
    return { canDiscount: false, enabled: false };
  }
}

export type MySale = {
  id: string;
  order_number: string;
  grand_total: string;
  currency_code: string;
  payment_method?: string;
  placed_at: string;
};

// The caller's own in-store sales since midnight in the store's timezone;
// null when they couldn't be loaded.
export async function getMySalesToday(storeId: string, session: SessionHeaders): Promise<MySale[] | null> {
  try {
    const res = await fetch(`${base(storeId)}/sales`, { cache: "no-store", headers: commonHeaders(session) });
    if (!res.ok) return null;
    const body = (await res.json()) as { data?: MySale[] };
    return body.data ?? [];
  } catch {
    return null;
  }
}

export type InStoreSettings = { cashier_discounts_enabled: boolean; in_store_enabled: boolean; abn?: string };

// Owner and admin only; null when it can't be read.
export async function getInStoreSettings(storeId: string, session: SessionHeaders): Promise<InStoreSettings | null> {
  try {
    const res = await fetch(`${base(storeId)}/settings`, { cache: "no-store", headers: commonHeaders(session) });
    return res.ok ? ((await res.json()) as InStoreSettings) : null;
  } catch {
    return null;
  }
}

export async function setInStoreSettings(
  storeId: string,
  body: Partial<InStoreSettings>,
  session: SessionHeaders,
): Promise<MutationResult<InStoreSettings>> {
  const res = await fetch(`${base(storeId)}/settings`, {
    method: "PUT",
    cache: "no-store",
    headers: commonHeaders(session),
    body: JSON.stringify(body),
  });
  if (res.ok) return { ok: true, data: (await res.json()) as InStoreSettings };
  return { ok: false, error: await parseMutationError(res) };
}

export async function quoteInStoreSale(
  storeId: string,
  body: InStoreQuoteBody,
  session: SessionHeaders,
): Promise<MutationResult<InStoreQuote>> {
  const res = await fetch(`${base(storeId)}/quote`, {
    method: "POST",
    cache: "no-store",
    headers: commonHeaders(session),
    body: JSON.stringify(body),
  });
  if (res.ok) return { ok: true, data: (await res.json()) as InStoreQuote };
  return { ok: false, error: await parseMutationError(res) };
}

export async function recordInStoreSale(
  storeId: string,
  body: InStoreSaleBody,
  session: SessionHeaders,
): Promise<SaleResult> {
  let res: Response;
  try {
    res = await fetch(`${base(storeId)}/sales`, {
      method: "POST",
      cache: "no-store",
      headers: commonHeaders(session),
      body: JSON.stringify(body),
    });
  } catch {
    return { ok: false, kind: "unreachable" };
  }
  if (res.status >= 500) return { ok: false, kind: "unreachable" };

  const json = (await res.json().catch(() => null)) as Record<string, unknown> | null;
  if (res.ok) {
    return {
      ok: true,
      orderId: String(json?.id ?? ""),
      orderNumber: String(json?.order_number ?? ""),
      grandTotal: String(json?.grand_total ?? ""),
      reused: res.status === 200,
    };
  }
  if (json?.error === "out_of_stock") return { ok: false, kind: "out_of_stock", variantId: String(json.variant_id ?? "") };
  if (json?.error === "total_changed") return { ok: false, kind: "total_changed", grandTotal: String(json.grand_total ?? "") };
  return { ok: false, kind: "rejected", message: String(json?.message || "The sale was refused. Please try again.") };
}

export type InStoreReceiptBody = { send: false } | { send: true; email: string };

// Mints a receipt link for an in-store sale, and emails it when send is set.
export async function requestInStoreReceipt(
  storeId: string,
  orderId: string,
  body: InStoreReceiptBody,
  session: SessionHeaders,
): Promise<MutationResult<{ url: string }>> {
  const res = await fetch(`${base(storeId)}/sales/${encodeURIComponent(orderId)}/receipt`, {
    method: "POST",
    cache: "no-store",
    headers: commonHeaders(session),
    body: JSON.stringify(body),
  });
  if (res.ok) return { ok: true, data: (await res.json()) as { url: string } };
  return { ok: false, error: await parseMutationError(res) };
}

export type OutsideRefundBody = {
  refund_request_id: string;
  amount: string;
  method: string;
  reason?: string;
  items: { order_item_id: string; quantity: number }[];
};

// Records a refund given on the shop's own terminal or in cash (#1110).
export async function recordOutsideRefund(
  storeId: string,
  orderId: string,
  body: OutsideRefundBody,
  session: SessionHeaders,
): Promise<MutationResult<{ payment_status: string; refunded_amount: string; reused: boolean }>> {
  const res = await fetch(`${base(storeId)}/sales/${encodeURIComponent(orderId)}/refund`, {
    method: "POST",
    cache: "no-store",
    headers: commonHeaders(session),
    body: JSON.stringify(body),
  });
  if (res.ok) return { ok: true, data: await res.json() };
  return { ok: false, error: await parseMutationError(res) };
}
