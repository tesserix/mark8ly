import Link from "next/link";

import type { AssistedSummary } from "@/lib/assistedOnboarding";
import { assistedSetupCopy as copy } from "@/lib/copy/assistedSetup";

const AI_STATUSES = ["reading", "ready_to_check", "creating", "failed"] as const;
type AIStatus = (typeof AI_STATUSES)[number];

/**
 * Offer to set the store up (from files when AI setup is on, else by our team),
 * or the status of the run or request once one exists.
 */
export function AssistedSetupEntry({ status, aiEnabled = false, ai = false, runsLeft }: AssistedSummary) {
  if (ai && status === "completed") return <AfterAIRun runsLeft={runsLeft} />;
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

const linkClass = "text-sm font-medium text-[color:var(--moss-700)] underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--moss-700)]";

/** After a finished AI run: photos are free, more products use a run, pages are edited in Settings. */
function AfterAIRun({ runsLeft }: { runsLeft?: number }) {
  const runs = runsLeft === undefined ? "" : ` (${runsLeft === 1 ? "1 run" : `${runsLeft} runs`} left)`;
  return (
    <section className="flex flex-col items-start gap-2 border-t border-border-subtle py-8" aria-label="Assisted setup">
      <h2 className="font-serif text-xl font-medium text-foreground">{copy.afterAI.title}</h2>
      <p className="max-w-prose text-sm text-foreground-secondary">{copy.afterAI.body}</p>
      <ul className="flex flex-wrap gap-x-6 gap-y-2">
        <li><Link href="/products/photos" className={linkClass}>Add photos</Link></li>
        <li>
          {runsLeft === 0
            ? <Link href="/products/new" className={linkClass}>Add a product</Link>
            : <Link href={copy.href} className={linkClass}>Add more from a spreadsheet{runs}</Link>}
        </li>
        <li><Link href="/settings/pages" className={linkClass}>Edit your pages</Link></li>
      </ul>
    </section>
  );
}
