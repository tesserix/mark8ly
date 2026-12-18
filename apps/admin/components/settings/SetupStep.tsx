import type { ReactNode } from "react";

export type StepStatus = "done" | "todo" | "optional" | "attention";

const STATUS_LABEL: Record<StepStatus, string> = {
  done: "Done",
  todo: "Needs setup",
  attention: "Needs attention",
  optional: "Optional",
};

const STATUS_CLASS: Record<StepStatus, string> = {
  done: "border-[color:var(--moss-700)]/30 text-[color:var(--moss-700)]",
  todo: "border-[color:var(--signal,#B7410E)]/40 text-[color:var(--signal,#B7410E)]",
  attention: "border-[color:var(--signal,#B7410E)]/40 text-[color:var(--signal,#B7410E)]",
  optional: "border-border-subtle text-foreground-secondary",
};

type Props = {
  number: number;
  title: string;
  summary?: string;
  status: StepStatus;
  /** Open on first render; callers open the first unfinished step. */
  defaultOpen?: boolean;
  children: ReactNode;
};

export function SetupStep({ number, title, summary, status, defaultOpen = false, children }: Props) {
  return (
    <li>
      <details
        open={defaultOpen}
        className="group rounded-lg border border-border-subtle bg-background-secondary"
      >
        <summary className="flex cursor-pointer list-none flex-wrap items-center gap-3 px-4 py-3 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--moss-700)] [&::-webkit-details-marker]:hidden">
          <span
            aria-hidden="true"
            className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full border border-border-subtle text-sm text-foreground-secondary"
          >
            {number}
          </span>
          <span className="min-w-0 flex-1">
            <span className="block font-medium text-foreground">{title}</span>
            {summary && (
              <span className="block text-sm text-foreground-secondary">{summary}</span>
            )}
          </span>
          <span
            className={`rounded-full border px-2.5 py-0.5 text-xs font-medium ${STATUS_CLASS[status]}`}
          >
            {STATUS_LABEL[status]}
          </span>
          <span
            aria-hidden="true"
            className="text-foreground-secondary transition-transform group-open:rotate-180"
          >
            ▾
          </span>
        </summary>
        <div className="space-y-4 border-t border-border-subtle px-4 py-4">{children}</div>
      </details>
    </li>
  );
}

/** Index of the first step that still needs the merchant, else -1. */
export function firstOpenStep(statuses: StepStatus[]): number {
  return statuses.findIndex((s) => s === "todo" || s === "attention");
}
