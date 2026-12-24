"use client";

// The building blocks every Shipping → Connect panel uses, so Shippit,
// ShipStation, other couriers and Your own courier read the same way:
// Ships from → Account → At checkout, then Cancel · Save.

import { createContext, useContext, type ReactNode } from "react";
import Link from "next/link";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@tesserix/web";
import type { Warehouse } from "@/lib/api/warehouses-api";
import { cardPrimaryBtn, cardSecondaryBtn, useCloseCard } from "./ProviderCard";

export function PanelSection({
  title,
  hint,
  children,
}: {
  title: string;
  hint?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section
      className="grid gap-3 border-b border-dashed border-border-subtle pb-5 last:border-b-0 sm:grid-cols-[11rem_1fr] sm:gap-6"
      aria-label={title}
    >
      <div>
        <h4 className="text-sm font-semibold text-foreground">{title}</h4>
        {hint && <p className="mt-1 text-xs text-foreground-tertiary">{hint}</p>}
      </div>
      <div className="min-w-0 space-y-3">{children}</div>
    </section>
  );
}

export const addressLine = (w: Warehouse) =>
  [w.line1, w.line2, w.city, w.region, w.postal_code, w.country_code].filter(Boolean).join(", ");

/** On the Shipping page: go back to step 1, Ships from. Elsewhere Change links there. */
export const ShipsFromChange = createContext<(() => void) | null>(null);

/** One warehouse: a read-only line. Several: a picker. None: add one. */
export function ShipsFrom({
  id,
  warehouses,
  value,
  onChange,
  disabled,
  emptyText = "Add a warehouse before connecting this courier.",
}: {
  id: string;
  warehouses: Warehouse[];
  value: string;
  onChange: (id: string) => void;
  disabled?: boolean;
  emptyText?: string;
}) {
  const goShipsFrom = useContext(ShipsFromChange);
  if (warehouses.length === 0) {
    return (
      <p className="text-sm">
        {emptyText}{" "}
        <Link href="/settings/shipping#warehouses" className="underline underline-offset-4">
          Add a warehouse
        </Link>
      </p>
    );
  }
  const selected = warehouses.find((w) => w.id === value);
  return (
    <div className="flex max-w-xl flex-wrap items-start justify-between gap-3 rounded-md border border-border-subtle bg-background-secondary px-3 py-2.5">
      {warehouses.length === 1 ? (
        <div className="ph-no-capture" data-private="true">
          <p className="text-sm font-medium">{warehouses[0]!.name}</p>
          <p className="text-sm text-foreground-secondary">{addressLine(warehouses[0]!)}</p>
        </div>
      ) : (
        <div className="min-w-0 flex-1 space-y-1">
          <label htmlFor={id} className="sr-only">Warehouse</label>
          <Select value={value || undefined} onValueChange={onChange} disabled={disabled}>
            <SelectTrigger id={id} className="w-full">
              <SelectValue placeholder="Choose a warehouse" />
            </SelectTrigger>
            <SelectContent>
              {warehouses.map((w) => (
                <SelectItem key={w.id} value={w.id}>
                  {w.name} — {w.city}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          {selected && (
            <p className="text-sm text-foreground-secondary ph-no-capture" data-private="true">
              {addressLine(selected)}
            </p>
          )}
        </div>
      )}
      {goShipsFrom ? (
        <button type="button" onClick={goShipsFrom} className="text-sm underline underline-offset-4">
          Change
        </button>
      ) : (
        <Link href="/settings/shipping#warehouses" className="text-sm underline underline-offset-4">
          Change
        </Link>
      )}
    </div>
  );
}

/** Test / Live as two buttons, the same in every panel. */
export function ModeToggle({
  value,
  onChange,
  disabled,
  liveDisabled,
  hint,
}: {
  value: "test" | "live";
  onChange: (mode: "test" | "live") => void;
  disabled?: boolean;
  liveDisabled?: boolean;
  hint?: ReactNode;
}) {
  const btn = (mode: "test" | "live", label: string) => (
    <button
      type="button"
      aria-pressed={value === mode}
      disabled={disabled || (mode === "live" && liveDisabled)}
      onClick={() => onChange(mode)}
      className={`px-3 py-1.5 text-sm font-medium disabled:cursor-not-allowed disabled:opacity-40 ${
        value === mode ? "bg-[color:var(--ink-900)] text-[color:var(--primary-foreground)]" : "text-foreground"
      }`}
    >
      {label}
    </button>
  );
  return (
    <div className="space-y-1.5">
      <span aria-hidden="true" className="block text-sm font-medium">Mode</span>
      <div role="group" aria-label="Mode" className="inline-flex overflow-hidden rounded-md border border-[color:var(--ink-900)]/10">
        {btn("test", "Test")}
        {btn("live", "Live")}
      </div>
      {hint && <p className="text-xs text-foreground-secondary">{hint}</p>}
    </div>
  );
}

/** The last line of every Account section: how this courier's key gets checked. */
export function ConnectionLine({ children }: { children: ReactNode }) {
  return (
    <div className="space-y-1.5">
      <span className="block text-sm font-medium">Connection</span>
      <div className="flex flex-wrap items-center gap-3 text-sm text-foreground-secondary">{children}</div>
    </div>
  );
}

/** Cancel closes the card; the primary button submits. */
export function PanelFooter({
  label,
  pending,
  disabled,
  onSave,
}: {
  /** Omit when there is nothing to save: the footer is just Close. */
  label?: string;
  pending?: boolean;
  disabled?: boolean;
  /** Omit for a submit button inside a form. */
  onSave?: () => void;
}) {
  const close = useCloseCard();
  if (!label)
    return close ? (
      <div className="flex justify-end pt-1">
        <button type="button" className={cardSecondaryBtn} onClick={close}>Close</button>
      </div>
    ) : null;
  return (
    <div className="flex justify-end gap-2 pt-1">
      {close && (
        <button type="button" className={cardSecondaryBtn} disabled={pending} onClick={close}>
          Cancel
        </button>
      )}
      <button
        type={onSave ? "button" : "submit"}
        onClick={onSave}
        disabled={pending || disabled}
        className={cardPrimaryBtn}
      >
        {pending ? "Saving…" : label}
      </button>
    </div>
  );
}
