"use client";

// apps/storefront/app/cart/page.tsx
//
// Cart page. Lists items from useCart(), qty controls, remove,
// subtotal, and a disabled checkout button. Per-store via the
// CartProvider's slug scoping.

import { lineKey, type CartItemPersonalisation } from "@/lib/cart";
import { ProductImage } from "@/components/ProductImage";
import Link from "next/link";
import { useCart } from "@/components/CartProvider";
import { StorefrontNav } from "@/components/StorefrontNav";
import { OrdersPausedNotice, useOrdersAccepting } from "@/components/OrdersPausedNotice";
import {
  PersonalisationSummary,
  hasExpiredUpload,
} from "@/components/personalisation/PersonalisationSummary";
import { usePersonalisationPreviews } from "@/components/personalisation/usePersonalisationPreviews";
import { emptyPreviewLookup, type PreviewLookup } from "@/lib/personalisation-previews";
import { moneyLocale } from "@/lib/money-locale";

export default function CartPage() {
  const { storeSlug, items, updateQty, remove, subtotal, count, clear, stockNotice } = useCart();
  // One request for the whole cart, re-signed on render because the URLs
  // expire in minutes and cannot be stored alongside the line (#966).
  const previews = usePersonalisationPreviews(storeSlug, items);
  const accepting = useOrdersAccepting(storeSlug);
  const blockedLines = items.filter((i) => hasExpiredUpload(i.personalisation, previews)).length;

  return (
    <div className="min-h-screen bg-[color:var(--storefront-background,var(--paper-200))]">
      <StorefrontNav />
      <main id="main" className="mx-auto max-w-3xl px-6 py-12 sm:px-8">
        <h1 className="font-[family-name:var(--storefront-heading-font,var(--font-source-serif))] text-3xl text-[color:var(--storefront-text,var(--ink-900))]">
          Cart
        </h1>
        {stockNotice && (
          <p role="status" className="mt-4 rounded-md border border-[color:var(--storefront-text,var(--ink-900))]/15 px-4 py-3 text-sm text-[color:var(--storefront-text,var(--ink-900))]">
            {stockNotice}
          </p>
        )}

        {items.length === 0 ? (
          <EmptyCart />
        ) : (
          <>
            <ul className="mt-8 divide-y divide-[color:var(--storefront-text,var(--ink-900))]/10">
              {items.map((item) => {
                // One key for both React's reconciliation and the cart's
                // own identity (#964). A variant can now appear on several
                // lines, so the old `productId-variantId` React key would
                // have collided as soon as personalisation shipped.
                const key = lineKey(item);
                return (
                  <CartRow
                    key={key}
                    item={item}
                    previews={previews}
                    onQtyChange={(qty) => updateQty(key, qty)}
                    onRemove={() => remove(key)}
                  />
                );
              })}
            </ul>

            <footer className="mt-8 border-t border-[color:var(--storefront-text,var(--ink-900))]/10 pt-6">
              <div aria-live="polite" className="flex items-baseline justify-between">
                <p className="text-sm text-[color:var(--storefront-text,var(--ink-900))] opacity-60">
                  {count} {count === 1 ? "item" : "items"}
                </p>
                <p
                  className="font-[family-name:var(--storefront-heading-font,var(--font-source-serif))] text-2xl text-[color:var(--storefront-text,var(--ink-900))]"
                  style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}
                >
                  {formatSubtotal(subtotal, items[0]?.currencyCode ?? "USD")}
                </p>
              </div>

              {/* The explanation lives on the offending LINE, not here
                  (#966). This only says where to look: a buyer who has
                  decided to pay needs to be sent to the thing that is
                  wrong, not told something is wrong. Checkout is still
                  withheld, because the server will reject the whole cart
                  for one expired upload and a failed payment attempt is a
                  worse way to find that out. */}
              {!accepting ? <OrdersPausedNotice /> : null}

              {blockedLines > 0 ? (
                <p
                  role="status"
                  className="mt-4 text-sm text-[color:var(--storefront-accent,var(--moss-700))]"
                >
                  {blockedLines === 1
                    ? "One item needs its photo uploaded again before you can check out."
                    : `${blockedLines} items need their photos uploaded again before you can check out.`}
                </p>
              ) : null}

              <div className="mt-6 flex items-center gap-4">
                {blockedLines > 0 || !accepting ? (
                  <span
                    aria-disabled="true"
                    className="cursor-not-allowed rounded-md bg-[color:var(--storefront-accent,var(--ink-900))] px-6 py-3 text-sm font-medium text-[color:var(--storefront-on-accent,var(--paper-200))] opacity-40"
                  >
                    Checkout
                  </span>
                ) : (
                  <Link
                    href="/checkout"
                    className="rounded-md bg-[color:var(--storefront-accent,var(--ink-900))] px-6 py-3 text-sm font-medium text-[color:var(--storefront-on-accent,var(--paper-200))] transition-opacity duration-150 hover:opacity-90 active:opacity-80 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--storefront-accent,var(--moss-700))]"
                  >
                    Checkout
                  </Link>
                )}
                <button
                  type="button"
                  onClick={clear}
                  className="text-sm text-[color:var(--storefront-text,var(--ink-900))] opacity-50 transition-opacity hover:opacity-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--storefront-accent,var(--moss-700))]"
                >
                  Clear cart
                </button>
              </div>
            </footer>
          </>
        )}
      </main>
    </div>
  );
}

// ---------------------------------------------------------------------------
// Sub-components
// ---------------------------------------------------------------------------

function EmptyCart() {
  return (
    <div className="mt-12 text-center">
      <p className="text-lg text-[color:var(--storefront-text,var(--ink-900))] opacity-60">
        Your cart is empty.
      </p>
      <Link
        href="/products"
        className="mt-4 inline-block text-sm font-semibold text-[color:var(--storefront-accent,var(--moss-700))] transition-opacity hover:opacity-80 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--storefront-accent,var(--moss-700))]"
      >
        Continue shopping →
      </Link>
    </div>
  );
}

interface CartRowProps {
  item: {
    productId: string;
    variantId: string;
    handle: string;
    title: string;
    priceAmount: string;
    currencyCode: string;
    qty: number;
    imageUrl?: string;
    personalisation?: readonly CartItemPersonalisation[];
  };
  previews?: PreviewLookup;
  onQtyChange: (qty: number) => void;
  onRemove: () => void;
}

function CartRow({ item, previews = emptyPreviewLookup, onQtyChange, onRemove }: CartRowProps) {
  const lineTotal = Number.parseFloat(item.priceAmount) * item.qty;

  return (
    <li className="flex gap-4 py-6">
      {item.imageUrl ? (
        <div className="relative h-20 w-20 shrink-0 overflow-hidden rounded-md bg-[color:var(--storefront-background,var(--paper-200))]">
          <ProductImage
            src={item.imageUrl}
            alt={item.title}
            fill
            sizes="80px"
            className="object-cover"
          />
        </div>
      ) : (
        <div className="h-20 w-20 shrink-0 rounded-md bg-[color:var(--storefront-background,var(--paper-200))]" />
      )}

      <div className="flex flex-1 flex-col justify-between">
        <div className="flex items-start justify-between">
          <Link
            href={`/products/${item.handle}`}
            className="text-sm font-medium text-[color:var(--storefront-text,var(--ink-900))] hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--storefront-accent,var(--moss-700))]"
          >
            {item.title}
          </Link>
          <p
            className="text-sm text-[color:var(--storefront-text,var(--ink-900))]"
            style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}
          >
            {formatSubtotal(lineTotal, item.currencyCode)}
          </p>
        </div>

        {/* What the buyer chose, with their own thumbnail. Without this
            two personalised lines of one variant are the same row, and
            the stepper they just pressed could have been either (#966). */}
        <PersonalisationSummary
          entries={item.personalisation}
          previews={previews}
        />

        <div className="mt-2 flex items-center gap-3">
          <label className="sr-only" htmlFor={`qty-${item.variantId}`}>
            Quantity for {item.title}
          </label>
          <div className="flex items-center rounded-md border border-[color:var(--storefront-text,var(--ink-900))]/15">
            <button
              type="button"
              disabled={item.qty <= 1}
              onClick={() => onQtyChange(item.qty - 1)}
              aria-label={`Decrease quantity of ${item.title}`}
              className="px-2 py-1 text-sm text-[color:var(--storefront-text,var(--ink-900))] opacity-60 transition-opacity hover:opacity-100 disabled:opacity-20 disabled:cursor-not-allowed focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--storefront-accent,var(--moss-700))]"
            >
              −
            </button>
            <input
              id={`qty-${item.variantId}`}
              type="number"
              min={1}
              max={999}
              value={item.qty}
              onChange={(e) => {
                const n = Number.parseInt(e.target.value, 10);
                if (Number.isFinite(n) && n > 0) onQtyChange(n);
              }}
              className="w-10 bg-transparent text-center text-sm text-[color:var(--storefront-text,var(--ink-900))] [appearance:textfield] focus:outline-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--storefront-accent,var(--moss-700))] [&::-webkit-inner-spin-button]:appearance-none [&::-webkit-outer-spin-button]:appearance-none"
            />
            <button
              type="button"
              onClick={() => onQtyChange(item.qty + 1)}
              aria-label={`Increase quantity of ${item.title}`}
              className="px-2 py-1 text-sm text-[color:var(--storefront-text,var(--ink-900))] opacity-60 transition-opacity hover:opacity-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--storefront-accent,var(--moss-700))]"
            >
              +
            </button>
          </div>

          <button
            type="button"
            onClick={onRemove}
            className="text-xs text-[color:var(--storefront-text,var(--ink-900))] opacity-40 transition-opacity hover:opacity-80 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--storefront-accent,var(--moss-700))]"
          >
            Remove
          </button>
        </div>
      </div>
    </li>
  );
}

function formatSubtotal(amount: number, currencyCode: string): string {
  try {
    return new Intl.NumberFormat(moneyLocale(currencyCode), {
      style: "currency",
      currency: currencyCode,
    }).format(amount);
  } catch {
    return `${currencyCode} ${amount.toFixed(2)}`;
  }
}
