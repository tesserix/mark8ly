// apps/storefront/app/orders/[id]/page.tsx
//
// Order confirmation / status page. Server component. Resolves the
// store from the host, fetches the order by ID, and renders a
// read-only summary: order number, status, items, shipping address,
// payment status, and totals breakdown.

import { StatusChip } from "@/components/ui/StatusChip";
import { customerOrderStatus, isJustPlaced } from "@/lib/order-status";
import Image from "next/image";
import { ProductImage } from "@/components/ProductImage";
import Link from "next/link";
import { notFound } from "next/navigation";
import { headers } from "next/headers";

import { resolveStoreSlug } from "@/lib/slug";
import { fetchStoreBySlug } from "@/lib/api/platform-api";
import { confirmOrderPayment, fetchOrder, type Order, type OrderItem } from "@/lib/api/checkout-api";
import { taxRowLabel } from "@/lib/tax-label";
import { StorefrontNav } from "@/components/StorefrontNav";
import { PaymentPrompt } from "@/components/PaymentPrompt";
import { OrderTimeline } from "@/components/OrderTimeline";
import { ClearCartOnPaymentSuccess } from "@/components/ClearCartOnPaymentSuccess";
import { moneyLocale } from "@/lib/money-locale";

export const dynamic = "force-dynamic";

interface PageProps {
  params: Promise<{ id: string }>;
  searchParams: Promise<{ slug?: string; payment?: string }>;
}

async function resolveSlug(query: { slug?: string }): Promise<string> {
  const h = await headers();
  const host = h.get("host");
  return (
    query.slug ||
    await resolveStoreSlug(host)
  );
}

export default async function OrderPage({ params, searchParams }: PageProps) {
  const [{ id }, query] = await Promise.all([params, searchParams]);
  const slug = await resolveSlug(query);

  if (!slug || !id) {
    notFound();
  }

  // Back from a hosted payment page: have the provider confirm (PayPal
  // captures here) before reading the order, so it shows as paid.
  if (query.payment === "success") {
    await confirmOrderPayment(slug, id);
  }

  const [order, store] = await Promise.all([
    fetchOrder(slug, id),
    fetchStoreBySlug(slug).catch(() => null),
  ]);
  if (!order) {
    notFound();
  }

  // Stripe redirects back here with ?payment=success after a hosted
  // checkout. That's the right moment to drop the cart — the items are
  // now an order. The CartProvider mounts client-side so we use a small
  // island for the side effect.
  const paymentSuccess = query.payment === "success";
  const justPlaced = isJustPlaced(order.status, order.payment_status, order.shipment?.status ?? null);

  return (
    <main id="main" className="min-h-screen bg-[color:var(--storefront-background,var(--paper-200))]">
      <ClearCartOnPaymentSuccess shouldClear={paymentSuccess} storeSlug={slug} />
      <StorefrontNav storeName={store?.name} />
      <div className="mx-auto max-w-3xl px-6 pb-8 sm:px-8">
        <p className="text-xs font-semibold uppercase tracking-[0.18em] text-[color:var(--storefront-accent,var(--moss-700))]">
          {justPlaced ? "Thank you for your order" : "Your order"}
        </p>
        <h1 className="mt-2 font-[family-name:var(--storefront-heading-font,var(--font-source-serif))] text-3xl text-[color:var(--storefront-text,var(--ink-900))]">
          {order.order_number}
        </h1>
        <p className="mt-2 text-sm text-[color:var(--storefront-text,var(--ink-900))] opacity-60">
          {justPlaced
            ? "We\u2019ve received your order and will send you a confirmation email shortly."
            : "For details or help with this order, go to your account."}
        </p>

        {/* Status badges */}
        <div className="mt-4 flex flex-wrap items-center gap-3">
          {(() => {
            const st = customerOrderStatus(order.status, order.payment_status, order.shipment?.status ?? null);
            return <StatusChip tone={st.tone} size="md" withDot>{st.text}</StatusChip>;
          })()}
          {/* Cancel, return and track all live in the account; a guest gets there by
              signing in (or signing up) with the checkout email. */}
          <Link
            href={`/account/orders/${encodeURIComponent(order.id)}`}
            className="inline-flex items-center text-sm font-medium text-[color:var(--storefront-text,var(--ink-900))] underline underline-offset-4 hover:opacity-70"
          >
            Manage your order
          </Link>
        </div>

        {order.status !== "cancelled" && (
          <PaymentPrompt
            orderId={order.id}
            paymentStatus={order.payment_status}
            storeName={store?.name ?? ""}
          />
        )}

        <OrderTimeline
          orderId={order.id}
          initialShipment={order.shipment ?? null}
          initialTimeline={order.timeline ?? []}
          awaitingPayment={order.payment_status === "pending" && order.status !== "cancelled"}
        />

        {/* Items */}
        <section aria-labelledby="items-heading" className="mt-10">
          <h2
            id="items-heading"
            className="text-sm font-semibold uppercase tracking-[0.12em] text-[color:var(--storefront-text,var(--ink-900))] opacity-60"
          >
            Items
          </h2>
          <ul className="mt-4 divide-y divide-[color:var(--storefront-text,var(--ink-900))]/10">
            {order.items.map((item, i) => (
              <OrderItemRow key={i} item={item} />
            ))}
          </ul>
        </section>

        {/* Shipping address */}
        {order.shipping_address && (
          <section aria-labelledby="shipping-heading" className="mt-10">
            <h2
              id="shipping-heading"
              className="text-sm font-semibold uppercase tracking-[0.12em] text-[color:var(--storefront-text,var(--ink-900))] opacity-60"
            >
              Shipping address
            </h2>
            <address className="mt-4 text-sm not-italic leading-relaxed text-[color:var(--storefront-text,var(--ink-900))]">
              {order.shipping_address.name}
              <br />
              {order.shipping_address.line1}
              {order.shipping_address.line2 && (
                <>
                  <br />
                  {order.shipping_address.line2}
                </>
              )}
              <br />
              {order.shipping_address.city}
              {order.shipping_address.region && `, ${order.shipping_address.region}`}
              {order.shipping_address.postal_code && ` ${order.shipping_address.postal_code}`}
              <br />
              {order.shipping_address.country_code}
            </address>
          </section>
        )}

        {/* Totals */}
        <section aria-labelledby="totals-heading" className="mt-10 border-t border-[color:var(--storefront-text,var(--ink-900))]/10 pt-6">
          <h2 id="totals-heading" className="sr-only">
            Order totals
          </h2>
          <dl className="space-y-2 text-sm text-[color:var(--storefront-text,var(--ink-900))]">
            <div className="flex justify-between">
              <dt className="opacity-60">Subtotal</dt>
              <dd style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}>
                {formatPrice(order.subtotal, order.currency_code)}
              </dd>
            </div>
            <div className="flex justify-between">
              <dt className="opacity-60">Shipping</dt>
              <dd style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}>
                {formatPrice(order.shipping_total, order.currency_code)}
              </dd>
            </div>
            {Number(order.discount_total ?? 0) > 0 && (
              <div className="flex justify-between">
                <dt className="opacity-60">Discount</dt>
                <dd style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}>
                  −{formatPrice(order.discount_total!, order.currency_code)}
                </dd>
              </div>
            )}
            {Number(order.gift_card_total ?? 0) > 0 && (
              <div className="flex justify-between">
                <dt className="opacity-60">Paid by gift card</dt>
                <dd style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}>
                  −{formatPrice(order.gift_card_total!, order.currency_code)}
                </dd>
              </div>
            )}
            {!order.tax_inclusive && (
              <div className="flex justify-between">
                <dt className="opacity-60">Tax</dt>
                <dd style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}>
                  {formatPrice(order.tax_total, order.currency_code)}
                </dd>
              </div>
            )}
            <div className="flex justify-between border-t border-[color:var(--storefront-text,var(--ink-900))]/10 pt-2 font-medium">
              <dt>Total</dt>
              <dd
                className="font-[family-name:var(--storefront-heading-font,var(--font-source-serif))] text-lg"
                style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}
              >
                {formatPrice(order.grand_total, order.currency_code)}
              </dd>
            </div>
            {/* Prices include GST/VAT: a note under the total, not added (F153). */}
            {order.tax_inclusive && (
              <div className="flex justify-between text-xs opacity-60">
                <dt>{taxRowLabel(true, order.currency_code)}</dt>
                <dd style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}>
                  {formatPrice(order.tax_total, order.currency_code)}
                </dd>
              </div>
            )}
            {Number(order.refunded_amount ?? 0) > 0 && (
              <>
                <div className="flex justify-between">
                  <dt className="opacity-60">Refunded</dt>
                  <dd style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}>
                    −{formatPrice(order.refunded_amount!, order.currency_code)}
                  </dd>
                </div>
                <div className="flex justify-between font-medium">
                  <dt>Net paid</dt>
                  <dd style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}>
                    {formatPrice(String(Math.max(0, Number(order.grand_total) - Number(order.refunded_amount))), order.currency_code)}
                  </dd>
                </div>
              </>
            )}
          </dl>
        </section>

        {/* CTA */}
        <div className="mt-10">
          <Link
            href="/products"
            className="inline-block rounded-md bg-[color:var(--storefront-accent,var(--ink-900))] px-6 py-3 text-sm font-medium text-[color:var(--storefront-on-accent,var(--paper-200))] transition-opacity duration-150 hover:opacity-90 active:opacity-80 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--storefront-accent,var(--moss-700))]"
          >
            Continue shopping
          </Link>
        </div>
      </div>
    </main>
  );
}

// ---------------------------------------------------------------------------
// Sub-components
// ---------------------------------------------------------------------------


function OrderItemRow({ item }: { item: OrderItem }) {
  return (
    <li className="flex gap-4 py-4">
      {item.image_url ? (
        <div className="relative h-16 w-16 shrink-0 overflow-hidden rounded-md bg-[color:var(--storefront-background,var(--paper-200))]">
          <ProductImage
            src={item.image_url}
            alt={item.title_snapshot}
            fill
            sizes="64px"
            className="object-cover"
          />
        </div>
      ) : (
        <div className="h-16 w-16 shrink-0 rounded-md bg-[color:var(--storefront-accent,var(--ink-900))]/5" />
      )}
      <div className="flex flex-1 items-start justify-between">
        <div>
          <p className="text-sm font-medium text-[color:var(--storefront-text,var(--ink-900))]">
            {item.title_snapshot}
          </p>
          {/* What the buyer asked for, on their own order (#966).
              Without it two personalised lines of one variant are the
              same row, and they cannot tell which photo went where. */}
          {item.personalisation && item.personalisation.length > 0 && (
            <ul
              role="list"
              className="mt-2 flex flex-col gap-1.5 text-xs text-[color:var(--storefront-text,var(--ink-900))]/70"
            >
              {item.personalisation.map((p, i) => (
                <li key={`${p.field_label}-${i}`} className="flex items-start gap-2">
                  {p.has_artwork && p.preview_url ? (
                    <span className="relative h-8 w-8 shrink-0 overflow-hidden rounded border border-[color:var(--storefront-text,var(--ink-900))]/10">
                      {/* unoptimized: the bucket is private and the URL
                          is signed and short-lived, so Next's optimiser
                          would cache a link that outlives its own
                          signature. */}
                      <Image
                        src={p.preview_url}
                        alt={`Your image for ${p.field_label}`}
                        fill
                        sizes="32px"
                        className="object-cover"
                        unoptimized
                      />
                    </span>
                  ) : null}
                  <span className="flex min-w-0 flex-col gap-0.5">
                    <span className="font-medium">{p.field_label}</span>
                    {p.text_value ? (
                      // pre-wrap: the buyer's line breaks are theirs.
                      <>
                        <span className="whitespace-pre-wrap break-words">
                          {p.text_value}
                        </span>
                        {p.text_style ? (
                          <span className="opacity-70">{p.text_style}</span>
                        ) : null}
                      </>
                    ) : p.has_artwork ? (
                      <span className="opacity-70">Your photo</span>
                    ) : null}
                  </span>
                </li>
              ))}
            </ul>
          )}
          {item.option_summary && (
            <p className="mt-0.5 text-xs text-[color:var(--storefront-text,var(--ink-900))] opacity-50">
              {item.option_summary}
            </p>
          )}
          <p className="mt-0.5 text-xs text-[color:var(--storefront-text,var(--ink-900))] opacity-50">
            Qty {item.quantity}
          </p>
        </div>
        <p
          className="text-sm text-[color:var(--storefront-text,var(--ink-900))]"
          style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}
        >
          {formatPrice(item.line_total, item.currency_code)}
        </p>
      </div>
    </li>
  );
}

function formatPrice(amount: string, currencyCode: string): string {
  const n = Number.parseFloat(amount);
  if (!Number.isFinite(n)) return `${currencyCode} ${amount}`;
  try {
    return new Intl.NumberFormat(moneyLocale(currencyCode), {
      style: "currency",
      currency: currencyCode,
    }).format(n);
  } catch {
    return `${currencyCode} ${amount}`;
  }
}
