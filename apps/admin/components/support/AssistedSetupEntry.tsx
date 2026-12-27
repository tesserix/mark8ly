import Link from "next/link";

import type { AssistedStatus } from "@/lib/assistedOnboarding";
import { assistedSetupCopy as copy } from "@/lib/copy/assistedSetup";

const AI_STATUSES = ["reading", "ready_to_check", "creating", "failed"] as const;
type AIStatus = (typeof AI_STATUSES)[number];

/**
 * Offer to set the store up (from files when AI setup is on, else by our team),
 * or the status of the run or request once one exists.
 */
export function AssistedSetupEntry({ status, aiEnabled = false }: { status: AssistedStatus; aiEnabled?: boolean }) {
  const sent = status === "requested" || status === "in_progress" || status === "completed";
  const running = (AI_STATUSES as readonly string[]).includes(status);
  const text = sent
    ? copy.status[status as "requested" | "in_progress" | "completed"]
    : running
      ? copy.ai[status as AIStatus]
      : aiEnabled
        ? copy.fromFiles
        : copy.offer;
  const cta = sent ? copy.status.cta : running ? copy.ai.cta : aiEnabled ? copy.fromFiles.cta : copy.offer.cta;
  return (
    <section className="flex flex-col items-start gap-2 border-t border-border-subtle py-8" aria-label="Assisted setup">
      <h2 className="font-serif text-xl font-medium text-foreground">{text.title}</h2>
      <p className="max-w-prose text-sm text-foreground-secondary">{text.body}</p>
      <Link
        href={copy.href}
        className="text-sm font-medium text-[color:var(--moss-700)] underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--moss-700)]"
      >
        {cta}
      </Link>
    </section>
  );
}
