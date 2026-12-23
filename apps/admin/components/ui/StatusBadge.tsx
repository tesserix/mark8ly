import type { ReactNode } from "react";

export type StatusTone =
  | "success"
  | "pending"
  | "warning"
  | "danger"
  | "neutral"
  | "info";

const TONES: Record<StatusTone, { chip: string; dot: string }> = {
  success: {
    chip: "bg-[color:var(--moss-700)]/10 text-[color:var(--moss-700)]",
    dot: "bg-[color:var(--moss-700)]",
  },
  pending: {
    chip: "border border-[color:var(--ink-900)]/25 bg-transparent text-foreground-secondary",
    dot: "border border-[color:var(--ink-900)]/60 bg-transparent",
  },
  warning: {
    chip: "bg-[color:var(--warning)]/10 text-[color:var(--warning)]",
    dot: "bg-[color:var(--warning)]",
  },
  danger: {
    chip: "bg-[color:var(--danger)]/10 text-[color:var(--danger)]",
    dot: "bg-[color:var(--danger)]",
  },
  neutral: {
    chip: "bg-[color:var(--ink-900)]/5 text-foreground-secondary",
    dot: "bg-[color:var(--ink-900)]/40",
  },
  info: {
    chip: "bg-[color:var(--ink-900)]/5 text-foreground",
    dot: "bg-[color:var(--ink-900)]",
  },
};

export function StatusBadge({
  tone,
  children,
  className = "",
  title,
}: {
  tone: StatusTone;
  children: ReactNode;
  className?: string;
  title?: string;
}) {
  const t = TONES[tone];
  return (
    <span
      title={title}
      className={`inline-flex items-center gap-1.5 whitespace-nowrap rounded-full px-2.5 py-0.5 text-xs font-medium ${t.chip} ${className}`}
    >
      <span aria-hidden="true" className={`h-1.5 w-1.5 rounded-full ${t.dot}`} />
      {children}
    </span>
  );
}
