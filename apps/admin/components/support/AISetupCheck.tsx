"use client";

import { useState } from "react";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@tesserix/web";

import type { AIState, PlanDiscount, PlanIssue, PlanProduct, PlanWarehouse, SetupPlan } from "@/lib/assistedOnboarding";

type Tab = "products" | "categories" | "stock" | "warehouses" | "discounts" | "not_imported";

const NO_CATEGORY = "__none__";

const list = <T,>(v: T[] | null | undefined): T[] => v ?? [];

/** Why a discount code read from a file deserves a closer look; empty when it looks ordinary. */
export function discountRisks(d: PlanDiscount, cheapest: number): string[] {
  const type = d.type.replace(" ", "_");
  const value = Number(d.value);
  const big =
    type === "percentage" ? (value >= 50 ? `${d.value}% off` : "")
    : type === "free_shipping" ? (d.applies === "all" || !d.applies ? "free shipping" : "")
    : cheapest > 0 && value >= cheapest ? `${d.value} off, as much as a product costs` : "";
  if (!big) return [];
  return [big, ...(d.applies === "all" || !d.applies ? ["on everything"] : []), ...(!d.ends && !d.limit ? ["no end date or use limit"] : [])];
}

/** Issues that belong to a product: by code, or by one of its SKUs. */
function issuesFor(p: PlanProduct, issues: PlanIssue[]): PlanIssue[] {
  const keys = new Set([p.code, ...list(p.variants).map((v) => v.sku)]);
  return issues.filter((i) => i.ref && keys.has(i.ref));
}

/** Drops a product and the stock lines of its SKUs (stock for an unknown SKU would itself be an issue). */
export function skipProduct(plan: SetupPlan, code: string): SetupPlan {
  const p = list(plan.products).find((x) => x.code === code);
  const skus = new Set(list(p?.variants).map((v) => v.sku));
  return {
    ...plan,
    products: list(plan.products).filter((x) => x.code !== code),
    stock: list(plan.stock).filter((s) => !skus.has(s.sku)),
  };
}

interface Props {
  ai: AIState;
  editable: boolean;
  saving: boolean;
  onChange: (plan: SetupPlan) => void;
}

export function AISetupCheck({ ai, editable, saving, onChange }: Props) {
  const plan = ai.plan!;
  const issues = plan.issues ?? [];
  // Older runs saved products with variants: null.
  const products = list(plan.products).map((p) => ({ ...p, variants: list(p.variants) }));
  const categories = list(plan.categories);
  const [tab, setTab] = useState<Tab>("products");
  const [all, setAll] = useState(false);
  const [prices, setPrices] = useState<Record<string, string>>({});
  // Warehouse edits kept here so each save carries every field typed so far, even before the last save returns.
  const [whEdits, setWhEdits] = useState<Record<string, Partial<PlanWarehouse>>>({});

  const flagged = new Set(products.filter((p) => issuesFor(p, issues).length > 0).map((p) => p.code));
  const ordered = [...products].sort((a, b) => Number(flagged.has(b.code)) - Number(flagged.has(a.code)));
  const placed = new Set(products.flatMap((p) => issuesFor(p, issues)));
  const general = issues.filter((i) => !placed.has(i));
  // One line per distinct problem: an AI run can repeat one (a missing warehouse) on every stock line.
  const grouped = [...general.reduce((m, i) => {
    const key = `${i.sheet}${i.ref ? `, ${i.ref}` : ""}: ${i.message}`;
    return m.set(key, (m.get(key) ?? 0) + 1);
  }, new Map<string, number>())];
  const variants = products.reduce((n, p) => n + p.variants.length, 0);
  const photos = Object.values(ai.photos ?? {}).reduce((n, l) => n + l.length, 0);

  const setProduct = (code: string, fn: (p: PlanProduct) => PlanProduct) =>
    onChange({ ...plan, products: products.map((p) => (p.code === code ? fn(p) : p)) });

  const commitPrice = (code: string, i: number) => {
    const key = `${code}#${i}`;
    const value = prices[key];
    if (value === undefined) return;
    setProduct(code, (p) => ({ ...p, variants: p.variants.map((v, j) => (j === i ? { ...v, price: value.trim() } : v)) }));
    setPrices(({ [key]: _, ...rest }) => rest);
  };

  const tabs: { id: Tab; label: string; count: number }[] = [
    { id: "products", label: "Products", count: products.length },
    { id: "categories", label: "Categories", count: categories.length },
    { id: "stock", label: "Stock", count: list(plan.stock).length },
    { id: "warehouses", label: "Warehouses", count: list(plan.warehouses).length },
    { id: "discounts", label: "Discounts", count: list(plan.discounts).length },
    { id: "not_imported", label: "Not imported", count: list(ai.not_imported).length },
  ];

  const disabled = !editable || saving;
  const th = "pb-3 px-3 text-left text-xs font-medium uppercase tracking-wider text-foreground-tertiary";
  const td = "px-3 py-2 align-top";

  const productTable = (rows: PlanProduct[]) => (
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-[color:var(--ink-900)]/15">
                <th className={th}>Product</th>
                <th className={th}>Category</th>
                <th className={th}>Price</th>
                <th className={th}>Photos</th>
                <th className={th}><span className="sr-only">Actions</span></th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border-subtle">
              {rows.map((p) => {
                const own = issuesFor(p, issues);
                const src = ai.sources?.[p.code];
                return (
                  <tr key={p.code} className={own.length ? "bg-[color:var(--danger)]/5" : undefined}>
                    <td className={td}>
                      <div className="font-medium text-foreground">{p.title}</div>
                      <div className="text-xs text-foreground-tertiary">
                        {p.variants.length} {p.variants.length === 1 ? "variant" : "variants"}
                        {src ? ` · from ${src.file}, row ${src.row}` : ""}
                      </div>
                      {own.map((i, n) => <div key={n} className="mt-1 text-xs text-[color:var(--danger)]">{i.message}</div>)}
                    </td>
                    <td className={`${td} w-48`}>
                      <Select
                        value={p.category || NO_CATEGORY}
                        onValueChange={(v) => setProduct(p.code, (x) => ({ ...x, category: v === NO_CATEGORY ? "" : v }))}
                        disabled={disabled}
                      >
                        <SelectTrigger aria-label={`Category for ${p.title}`}>
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectItem value={NO_CATEGORY}>No category</SelectItem>
                          {categories.map((c) => <SelectItem key={c.code} value={c.code}>{c.name}</SelectItem>)}
                        </SelectContent>
                      </Select>
                    </td>
                    <td className={`${td} w-40`}>
                      {p.variants.map((v, i) => (
                        <label key={`${v.sku}-${i}`} className="mb-1 flex items-center gap-2">
                          {p.variants.length > 1 && <span className="w-16 truncate text-xs text-foreground-tertiary">{[v.option1_value, v.option2_value].filter(Boolean).join(" / ") || v.sku}</span>}
                          <input
                            inputMode="decimal"
                            aria-label={`Price for ${p.title}${p.variants.length > 1 ? ` ${v.sku}` : ""}`}
                            value={prices[`${p.code}#${i}`] ?? v.price}
                            disabled={disabled}
                            onChange={(e) => setPrices((all) => ({ ...all, [`${p.code}#${i}`]: e.target.value }))}
                            onBlur={() => commitPrice(p.code, i)}
                            onKeyDown={(e) => { if (e.key === "Enter") commitPrice(p.code, i); }}
                            className="w-24 rounded border border-[#8f8c80] bg-white px-2 py-1 tabular-nums"
                          />
                        </label>
                      ))}
                    </td>
                    <td className={`${td} tabular-nums`}>{ai.photos?.[p.code]?.length ?? 0}</td>
                    <td className={`${td} text-right`}>
                      <button type="button" disabled={disabled} onClick={() => onChange(skipProduct(plan, p.code))} className="text-sm text-foreground-secondary underline disabled:opacity-50" aria-label={`Skip ${p.title}`}>
                        Skip
                      </button>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
  );

  const needs = issues.length;
  return (
    <div className="space-y-5">
      <ul aria-label="What we found" className="grid grid-cols-2 gap-3 sm:grid-cols-4">
        {[
          [products.length, products.length === 1 ? "product" : "products"],
          [variants, "sizes and colours"],
          [categories.length, categories.length === 1 ? "category" : "categories"],
          [photos, "photos matched"],
        ].map(([n, label]) => (
          <li key={label as string} className="rounded-lg border border-border-subtle p-3">
            <span className="block font-serif text-2xl tabular-nums text-foreground">{n}</span>
            <span className="text-xs text-foreground-secondary">{label}</span>
          </li>
        ))}
      </ul>

      {list(plan.discounts).length > 0 && (() => {
        const prices = products.flatMap((p) => p.variants.map((v) => Number(v.price))).filter((n) => n > 0);
        const cheapest = prices.length > 0 ? Math.min(...prices) : 0;
        const codes = list(plan.discounts);
        const risky = codes.map((d) => [d.code, discountRisks(d, cheapest)] as const).filter(([, r]) => r.length > 0);
        return (
          <section aria-label="Discount codes" className="space-y-1 rounded-lg border border-border-subtle p-4 text-sm">
            <p className="text-foreground">{codes.length} discount {codes.length === 1 ? "code" : "codes"} found. We add them paused: none work until you turn them on in Coupons.</p>
            {risky.length > 0 && (
              <ul className="space-y-1 text-[color:var(--danger)]">
                {risky.map(([code, r]) => <li key={code}>{code}: {r.join(", ")}</li>)}
              </ul>
            )}
          </section>
        );
      })()}

      {all && list(ai.notes).length > 0 && (
        <ul className="space-y-1 rounded-lg border border-border-subtle bg-[color:var(--moss-700)]/5 p-4 text-sm text-foreground-secondary">
          {list(ai.notes).map((n) => <li key={n}>{n}</li>)}
        </ul>
      )}



      {needs > 0 && (
        <section aria-label={`${needs} ${needs === 1 ? "thing needs" : "things need"} you`} className="space-y-2">
          <h3 className="font-medium text-foreground">{needs} {needs === 1 ? "thing needs" : "things need"} you</h3>
          {grouped.length > 0 && (
            <ul className="space-y-1 text-sm text-[color:var(--danger)]">
              {/* Rows are the validator's spreadsheet rows; an AI run has no spreadsheet, so name the item instead. */}
              {grouped.map(([text, n]) => <li key={text}>{text}{n > 1 ? ` (${n} lines)` : ""}</li>)}
            </ul>
          )}
          {!all && flagged.size > 0 && <div className="relative overflow-x-auto">{productTable(ordered.filter((p) => flagged.has(p.code)))}</div>}
          {!all && grouped.length > 0 && <p className="text-sm text-foreground-secondary">Fix these under See everything.</p>}
        </section>
      )}

      <button type="button" aria-expanded={all} onClick={() => setAll((v) => !v)} className="text-sm text-[color:var(--moss-700)] underline">
        {all ? "Hide the details" : "See everything"}
      </button>

      {all && (<>
      <nav role="tablist" aria-label="Everything we found" className="flex flex-wrap items-center gap-x-1 border-b border-border-subtle px-1">
        {tabs.map((t) => (
          <button
            key={t.id}
            type="button"
            role="tab"
            aria-selected={tab === t.id}
            onClick={() => setTab(t.id)}
            className={
              "flex shrink-0 items-baseline gap-1 border-b-2 px-2.5 py-2.5 text-[11px] font-semibold uppercase tracking-[0.08em] transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--moss-700)] " +
              (tab === t.id ? "border-[color:var(--ink-900)] text-foreground" : "border-transparent text-foreground-tertiary hover:text-foreground")
            }
          >
            {t.label} <span className="tabular-nums">{t.count}</span>
          </button>
        ))}
      </nav>

      <div role="tabpanel" className="relative overflow-x-auto">
        {tab === "products" && productTable(ordered)}

        {tab === "categories" && (
          <ul className="divide-y divide-border-subtle text-sm">
            {categories.map((c) => (
              <li key={c.code} className="flex justify-between gap-3 py-2">
                <span className="text-foreground">{c.parent ? `${categories.find((x) => x.code === c.parent)?.name ?? c.parent} › ` : ""}{c.name}</span>
                <span className="tabular-nums text-foreground-tertiary">{products.filter((p) => p.category === c.code).length} products</span>
              </li>
            ))}
          </ul>
        )}

        {tab === "stock" && (
          <table className="w-full text-sm">
            <thead><tr className="border-b border-[color:var(--ink-900)]/15"><th className={th}>SKU</th><th className={th}>Warehouse</th><th className={th}>Quantity</th></tr></thead>
            <tbody className="divide-y divide-border-subtle">
              {list(plan.stock).map((s) => (
                <tr key={`${s.sku}@${s.warehouse}`}><td className={td}>{s.sku}</td><td className={td}>{s.warehouse}</td><td className={`${td} tabular-nums`}>{s.qty}</td></tr>
              ))}
            </tbody>
          </table>
        )}

        {tab === "warehouses" && (
          // px-1: the panel scrolls sideways, which clips the fields' 4px focus ring at its edges.
          <ul className="divide-y divide-border-subtle px-1 text-sm">
            {list(plan.warehouses).map((w) => {
              const own = issues.filter((i) => i.ref === w.name);
              return (
                <li key={w.name} className="space-y-1 py-3">
                  <div className="font-medium text-foreground">{w.name}</div>
                  {/* Files rarely carry an address; the seller types it here rather than the AI guessing one. */}
                  <div className="grid gap-2 sm:grid-cols-2">
                    {([["line1", "Address"], ["city", "City"], ["postcode", "Postcode"], ["phone", "Phone"]] as const).map(([field, label]) => (
                      <label key={field} className="flex flex-col gap-1 text-foreground-secondary">
                        {label}
                        <input
                          defaultValue={w[field] ?? ""}
                          // Not disabled while saving: disabling the field just tabbed into drops keyboard focus.
                          disabled={!editable}
                          aria-label={`${label} for ${w.name}`}
                          onBlur={(e) => {
                            const value = e.target.value.trim();
                            const mine = { ...whEdits[w.name], [field]: value };
                            if (value === ((whEdits[w.name]?.[field] ?? w[field]) ?? "")) return;
                            const edits = { ...whEdits, [w.name]: mine };
                            setWhEdits(edits);
                            onChange({ ...plan, warehouses: list(plan.warehouses).map((x) => ({ ...x, ...edits[x.name] })) });
                          }}
                          className="rounded border border-[#8f8c80] bg-white px-2 py-1 text-foreground"
                        />
                      </label>
                    ))}
                  </div>
                  {w.country && <div className="text-xs text-foreground-tertiary">Country: {w.country}</div>}
                  {own.map((i, n) => <div key={n} className="text-xs text-[color:var(--danger)]">{i.message}</div>)}
                </li>
              );
            })}
          </ul>
        )}

        {tab === "discounts" && (
          <ul className="divide-y divide-border-subtle text-sm">
            {list(plan.discounts).map((d) => (
              <li key={d.code} className="flex items-start justify-between gap-3 py-2">
                <span>
                  <span className="font-medium text-foreground">{d.code}</span>{" "}
                  <span className="text-foreground-secondary">· {d.type === "percentage" ? `${d.value}% off` : d.type === "free_shipping" ? "Free shipping" : `${d.value} off`}</span>
                  {issues.filter((i) => i.ref === d.code).map((i, n) => <span key={n} className="block text-xs text-[color:var(--danger)]">{i.message}</span>)}
                </span>
                <button type="button" disabled={disabled} onClick={() => onChange({ ...plan, discounts: list(plan.discounts).filter((x) => x.code !== d.code) })} className="text-foreground-secondary underline disabled:opacity-50" aria-label={`Skip ${d.code}`}>
                  Skip
                </button>
              </li>
            ))}
          </ul>
        )}

        {tab === "not_imported" && (
          list(ai.not_imported).length === 0 ? (
            <p className="py-3 text-sm text-foreground-secondary">Everything in your files was used.</p>
          ) : (
            <ul className="divide-y divide-border-subtle text-sm">
              {list(ai.not_imported).map((s, n) => (
                <li key={n} className="py-2"><span className="text-foreground">{s.what}</span> <span className="text-foreground-tertiary">· {s.reason}</span></li>
              ))}
            </ul>
          )
        )}
      </div>
      </>)}
    </div>
  );
}
