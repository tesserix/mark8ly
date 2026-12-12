// Stock reservations taken when the shopper enters checkout. The hold is
// keyed server-side by the httpOnly mp_cart cookie, so nothing here needs to
// know or carry a cart identifier.

import type { CartItem } from "@/lib/cart";

export interface HoldItem {
  variant_id: string;
  quantity: number;
}

export interface HoldResponse {
  expires_at: string;
  items: HoldItem[];
}

// holdItemsFromCart collapses the cart to one line per variant. A hold sets
// the reserved quantity rather than adding to it, so two lines of the same
// variant must arrive summed or the second would silently shrink the first.
export function holdItemsFromCart(items: readonly CartItem[]): HoldItem[] {
  const byVariant = new Map<string, number>();
  for (const it of items) {
    if (!it.variantId || it.qty <= 0) continue;
    byVariant.set(it.variantId, (byVariant.get(it.variantId) ?? 0) + it.qty);
  }
  return [...byVariant].map(([variant_id, quantity]) => ({ variant_id, quantity }));
}

export class InsufficientStockError extends Error {
  constructor(message: string) {
    super(message);
    this.name = "InsufficientStockError";
  }
}

// reserveStock holds the cart's units for the checkout window. Throws
// InsufficientStockError when another shopper got there first.
export async function reserveStock(
  storeSlug: string,
  items: readonly CartItem[],
): Promise<HoldResponse | null> {
  const holdItems = holdItemsFromCart(items);
  if (holdItems.length === 0) return null;

  const res = await fetch(
    `/api/checkout/holds?store=${encodeURIComponent(storeSlug)}`,
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ items: holdItems }),
    },
  );
  if (res.status === 409) {
    const body = await res.json().catch(() => ({}));
    throw new InsufficientStockError(
      body.message ?? "One of your items just sold out.",
    );
  }
  if (!res.ok) return null;
  return (await res.json()) as HoldResponse;
}

// releaseStock hands the units back when the shopper leaves checkout. Failure
// is not surfaced: the hold expires on its own.
export async function releaseStock(storeSlug: string): Promise<void> {
  await fetch(`/api/checkout/holds?store=${encodeURIComponent(storeSlug)}`, {
    method: "DELETE",
    keepalive: true,
  }).catch(() => undefined);
}
