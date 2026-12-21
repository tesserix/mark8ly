import { noAccess } from "@/components/layout/NoAccess";
import { MarkReleaseSeen } from "@/components/shell/VersionLink";
import { RELEASES } from "@/lib/releases";

const dateLabel = (iso: string) =>
  new Date(iso + "T00:00:00Z").toLocaleDateString("en-GB", { day: "numeric", month: "long", year: "numeric", timeZone: "UTC" });

export default async function WhatsNewPage() {
  const denied = await noAccess("/whats-new");
  if (denied) return denied;

  return (
    <div className="space-y-10">
      <MarkReleaseSeen />
      <header className="space-y-3">
        <p className="eyebrow">Mark8ly</p>
        <h1 className="font-serif text-5xl font-medium tracking-tight text-foreground">What&rsquo;s new</h1>
        <p className="max-w-2xl text-base leading-7 text-foreground-secondary">
          What changed in each release. Have an idea? Suggest a feature from the Help button.
        </p>
      </header>

      <ol className="space-y-12">
        {RELEASES.map((r) => (
          <li key={r.version} className="space-y-5 border-t border-border-subtle pt-8">
            <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
              <h2 className="font-serif text-2xl text-foreground">{r.title}</h2>
              <span className="text-sm tabular-nums text-foreground-tertiary">
                {r.version} · <time dateTime={r.date}>{dateLabel(r.date)}</time>
              </span>
            </div>
            <p className="max-w-2xl text-base leading-7 text-foreground-secondary">{r.summary}</p>
            <ul className="grid gap-4 sm:grid-cols-2">
              {r.highlights.map((h) => (
                <li key={h.title} className="rounded-lg border border-border-subtle p-4">
                  <p className="text-sm font-medium text-foreground">{h.title}</p>
                  <p className="mt-1 text-sm leading-6 text-foreground-secondary">{h.body}</p>
                </li>
              ))}
            </ul>
          </li>
        ))}
      </ol>
    </div>
  );
}
