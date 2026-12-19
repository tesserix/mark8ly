import Link from "next/link";

import type { AssistedStatus } from "@/lib/assistedOnboarding";
import { assistedSetupCopy as copy } from "@/lib/copy/assistedSetup";

/** Offer to hand setup to the Mark8ly team, or the status of the request once one exists. */
export function AssistedSetupEntry({ status }: { status: AssistedStatus }) {
  const sent = status === "requested" || status === "in_progress" || status === "completed";
  const text = sent ? copy.status[status] : copy.offer;
  return (
    <section className="flex flex-col items-start gap-2 border-t border-border-subtle py-8" aria-label="Assisted setup">
      <h2 className="font-serif text-xl font-medium text-foreground">{text.title}</h2>
      <p className="max-w-prose text-sm text-foreground-secondary">{text.body}</p>
      <Link
        href={copy.href}
        className="text-sm font-medium text-[color:var(--moss-700)] underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--moss-700)]"
      >
        {sent ? copy.status.cta : copy.offer.cta}
      </Link>
    </section>
  );
}
