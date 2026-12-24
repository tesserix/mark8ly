"use client";

import { useState, type ReactNode } from "react";

/** Under the label panel: record a courier and tracking number instead of buying a label. */
export function ShipAnotherWay({ children }: { children: ReactNode }) {
  const [open, setOpen] = useState(false);
  return (
    <div className="mt-6 border-t border-dashed border-border-subtle pt-5">
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
        className="text-sm font-medium underline underline-offset-4"
      >
        Ship another way
      </button>
      <p className="mt-1 text-xs text-foreground-tertiary">
        Label failed or not wanted? Send it with any courier and add the tracking number here.
      </p>
      {open && <div className="mt-4">{children}</div>}
    </div>
  );
}
