import { isValidElement, type ReactElement, type ReactNode } from "react";
import { describe, expect, it } from "vitest";

import type { AdminOrder as Order, Store } from "@/lib/api/marketplace-api";
import { buildDocument } from "@/lib/invoices/build";
import { InvoicePdf } from "@/lib/invoices/InvoicePdf";

// Every string the document would print, in order. Expands our own
// components by calling them; react-pdf's primitives are kept as-is.
function texts(node: ReactNode): string[] {
  if (node == null || typeof node === "boolean") return [];
  if (typeof node === "string" || typeof node === "number") return [String(node)];
  if (Array.isArray(node)) return node.flatMap(texts);
  if (!isValidElement(node)) return [];
  const el = node as ReactElement<{ children?: ReactNode; render?: unknown }>;
  if (typeof el.type === "function") return texts((el.type as (p: unknown) => ReactNode)(el.props));
  const kids = ([] as ReactNode[]).concat(el.props.children ?? []);
  const leaf = kids.length > 0 && kids.every((k) => typeof k === "string" || typeof k === "number");
  return leaf ? [kids.join("")] : kids.flatMap(texts);
}

const order = (over: Partial<Order>) =>
  ({
    id: "o1",
    order_number: "M-SUG-1",
    status: "confirmed",
    payment_status: "paid",
    subtotal: "69.90",
    shipping_total: "10.00",
    tax_total: "7.27",
    discount_total: "0",
    grand_total: "79.90",
    currency_code: "AUD",
    items: [{ id: "i1", title_snapshot: "Candle", sku_snapshot: "C-1", unit_price: "34.95", quantity: 2, line_total: "69.90", currency_code: "AUD" }],
    addresses: [{ kind: "shipping", name: "A", line1: "1 St", city: "Sydney", country_code: "AU" }],
    refunded_amount: "0",
    placed_at: "2026-12-20T00:00:00Z",
    ...over,
  }) as unknown as Order;

const store = { id: "s1", name: "Sugarcoat", slug: "sugarcoat", country_code: "AU" } as unknown as Store;

const printed = (o: Order) =>
  texts(InvoicePdf({ doc: buildDocument({ kind: "invoice", order: o, branding: null, store, documentNumber: "INV-1" }) }));

describe("invoice totals (F153)", () => {
  it("an inclusive order prints Includes GST under the total, not as a row adding up to it", () => {
    const t = printed(order({ tax_inclusive: true }));
    const total = t.indexOf("Total");
    expect(t).not.toContain("Tax");
    expect(t.indexOf("Includes GST")).toBeGreaterThan(total);
    expect(t[t.indexOf("Includes GST") + 1]).toMatch(/7\.27/);
    expect(t[total + 1]).toMatch(/79\.90/);
  });

  it("an exclusive order prints Tax above the total, as before", () => {
    const t = printed(order({ tax_total: "8.00", grand_total: "87.90" }));
    expect(t.indexOf("Tax")).toBeGreaterThan(-1);
    expect(t.indexOf("Tax")).toBeLessThan(t.indexOf("Total"));
    expect(t.join(" ")).not.toMatch(/Includes/);
  });
});
