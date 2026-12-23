import type { Step } from "@/lib/order-progress";

function fmt(iso?: string): string {
  if (!iso) return "";
  try {
    return new Date(iso).toLocaleString(undefined, { month: "short", day: "numeric", hour: "numeric", minute: "2-digit" });
  } catch {
    return iso;
  }
}

/** A short vertical progress tracker: done, current, still to come, or a problem. */
export function StepList({ steps, className = "mt-5" }: { steps: Step[]; className?: string }) {
  return (
    <ol className={className} role="list">
      {steps.map((s, i) => {
        const last = i === steps.length - 1;
        const circle =
          s.state === "danger"
            ? "border-[color:var(--storefront-danger)] bg-[color:var(--storefront-danger-bg)] text-[color:var(--storefront-danger)]"
            : s.state === "warning"
              ? "border-[color:var(--storefront-warning)] bg-[color:var(--storefront-warning-bg)] text-[color:var(--storefront-warning)]"
              : s.state === "todo"
                ? "border-[color:var(--storefront-accent,var(--moss-700))]/30 bg-transparent text-transparent"
                : s.state === "current"
                  ? "border-[color:var(--storefront-accent,var(--moss-700))] bg-[color:var(--storefront-accent,var(--moss-700))] text-[color:var(--storefront-on-accent,#fff)] ring-4 ring-[color:var(--storefront-accent,var(--moss-700))]/15"
                  : "border-[color:var(--storefront-accent,var(--moss-700))]/80 bg-[color:var(--storefront-accent,var(--moss-700))]/90 text-[color:var(--storefront-on-accent,#fff)]";
        const label =
          s.state === "danger"
            ? "text-[color:var(--storefront-danger)] font-medium"
            : s.state === "warning"
              ? "text-[color:var(--storefront-warning)] font-medium"
              : s.state === "todo"
                ? "text-[color:var(--storefront-text,var(--ink-900))]/45"
                : s.state === "current"
                  ? "text-[color:var(--storefront-text,var(--ink-900))] font-semibold"
                  : "text-[color:var(--storefront-text,var(--ink-900))]/80";
        return (
          <li key={s.label} className="relative flex gap-4 pb-4 last:pb-0" aria-current={s.state === "current" ? "step" : undefined}>
            {!last && <span aria-hidden className="absolute left-[11px] top-6 bottom-0 w-px bg-[color:var(--storefront-accent,var(--moss-700))]/30" />}
            <span aria-hidden className={`relative z-10 grid h-6 w-6 shrink-0 place-items-center rounded-full border text-[11px] font-semibold ${circle}`}>
              {s.state === "danger" ? "×" : s.state === "warning" ? "!" : "✓"}
            </span>
            <div className="flex min-w-0 flex-1 flex-wrap items-baseline justify-between gap-x-4 pt-0.5">
              <p className={`text-sm leading-snug ${label}`}>
                {s.label}
                <span className="sr-only">{s.state === "todo" ? " (not yet)" : s.state === "current" ? " (latest)" : ""}</span>
              </p>
              {s.at && <p className="text-xs tabular-nums text-[color:var(--storefront-text,var(--ink-900))]/55">{fmt(s.at)}</p>}
            </div>
          </li>
        );
      })}
    </ol>
  );
}
