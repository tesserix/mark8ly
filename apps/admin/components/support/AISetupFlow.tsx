"use client";

import Link from "next/link";
import { useEffect, useState } from "react";

import { useConfirm } from "@/components/ui/ConfirmDialog";
import { CONSENT_TEXT, MAX_NOTE_CHARS, type AssistedRequest, type SetupPlan } from "@/lib/assistedOnboarding";

import { AISetupCheck } from "./AISetupCheck";
import { blanks } from "@/lib/assistedOnboarding";
import { AISetupPages, isPublished } from "./AISetupPages";

export const AI_STEPS = ["Upload", "Check", "Done"] as const;

export function AIProgress({ current }: { current: number }) {
  return (
    <ol aria-label="Setup progress" className="flex flex-col gap-2 text-sm sm:flex-row sm:gap-6">
      {AI_STEPS.map((label, i) => (
        <li key={label} aria-current={i === current ? "step" : undefined} className={i === current ? "font-medium text-foreground" : i < current ? "text-foreground-secondary" : "text-foreground-tertiary"}>
          <span aria-hidden>{i < current ? "✓ " : i === current ? "● " : "○ "}</span>
          {label}
          {i < current && <span className="sr-only"> (done)</span>}
        </li>
      ))}
    </ol>
  );
}

// The worker's progress lines (aisetup.Progress*); the current one may add detail, e.g. "(part 2 of 5)".
const READING_STEPS = ["Reading your files", "Matching your products", "Writing your pages and search descriptions"] as const;

function ReadingSteps({ progress }: { progress?: string }) {
  const at = Math.max(0, READING_STEPS.findIndex((s) => progress?.startsWith(s)));
  return (
    <ol aria-label="What we are doing" className="space-y-1.5 text-sm">
      {READING_STEPS.map((label, i) => (
        <li key={label} aria-current={i === at ? "step" : undefined} className={i === at ? "font-medium text-foreground" : i < at ? "text-foreground-secondary" : "text-foreground-tertiary"}>
          <span aria-hidden>{i < at ? "✓ " : i === at ? "● " : "○ "}</span>
          {i === at && progress ? progress : label}
          {i < at && <span className="sr-only"> (done)</span>}
        </li>
      ))}
    </ol>
  );
}

type Call = (path: string, init?: RequestInit) => Promise<{ ok: true; data: unknown } | { ok: false; message: string }>;

interface Props {
  req: AssistedRequest;
  editable: boolean;
  call: Call;
  refresh: () => Promise<void>;
  /** Leaves a finished run for a fresh upload; the next run only adds what is missing. */
  onAgain?: () => void;
}

const POLL_MS = 3000;

const STEP_LABELS: Record<string, string> = {
  warehouses: "Warehouses", categories: "Categories", products: "Products", stock: "Stock levels",
  discounts: "Discounts", storefront: "Storefront", pages: "Pages", seo: "Search descriptions",
};

/** An AI run after upload: reading, check, create, done or failed. */
export function AISetupFlow({ req, editable, call, refresh, onAgain }: Props) {
  const ai = req.ai!;
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [asking, setAsking] = useState(false);
  const [note, setNote] = useState("");
  const [consent, setConsent] = useState(false);
  const { confirm, dialog } = useConfirm();
  const working = req.status === "reading" || req.status === "creating";

  useEffect(() => {
    if (!working) return;
    const t = setInterval(() => void refresh(), POLL_MS);
    return () => clearInterval(t);
  }, [working, refresh]);

  async function post(path: string, body: unknown, method = "POST") {
    setSaving(true);
    setError(null);
    const r = await call(path, { method, body: JSON.stringify(body ?? {}) });
    setSaving(false);
    if (!r.ok) setError(r.message);
    await refresh();
    return r.ok;
  }

  async function startOver() {
    const go = await confirm({ title: "Start over?", message: "This setup is closed and nothing is added to your store. You can upload your files again.", confirmLabel: "Start over" });
    if (go) await post("/ai/start-over", {});
  }

  const pageList = ai.pages?.pages ?? [];
  const published = pageList.filter(isPublished);
  // Ticked pages with [blanks] left would go live with them: Create waits for them.
  const unfilled = published.filter((p) => blanks(p.body).length > 0);
  // A page the store already has is only added when the seller ticks Replace.
  const adding = published.filter((p) => !p.exists || p.replace).length;

  async function create() {
    const products = ai.plan?.products?.length ?? 0;
    const go = await confirm({
      title: "Create your store?",
      message: `We add ${products} ${products === 1 ? "product" : "products"} with their categories, stock, warehouses and discounts (paused)${adding > 0 ? `, and ${adding} ${adding === 1 ? "page" : "pages"}` : ""}. Anything already in your store is kept, and nothing is added twice.`,
      confirmLabel: "Create",
    });
    if (!go) return;
    const drafts = published.filter((p) => p.status === "draft");
    if (drafts.length > 0) {
      const ok = await post("/ai/pages", { pages: drafts.map((p) => ({ slug: p.slug, status: "approved", replace: !!p.replace, title: p.title, body: p.body })) }, "PUT");
      if (!ok) return;
    }
    await post("/ai/create", {});
  }

  const askPerson = (
    <div className="space-y-3 border-t border-border-subtle pt-4">
      {!asking ? (
        <p className="text-sm text-foreground-secondary">
          Prefer a person?{" "}
          <button type="button" disabled={!editable} onClick={() => setAsking(true)} className="text-[color:var(--moss-700)] underline disabled:opacity-50">Ask our team instead</button>
          . They use the files you already uploaded. You can ask once per store.
        </p>
      ) : (
        <div className="space-y-2">
          <label className="block text-sm">
            <span className="text-foreground-secondary">Anything we should know? (optional)</span>
            <textarea value={note} maxLength={MAX_NOTE_CHARS} onChange={(e) => setNote(e.target.value)} rows={3} className="mt-1 w-full rounded border border-border-subtle p-2" />
          </label>
          <label className="flex items-start gap-2 text-sm">
            <input type="checkbox" checked={consent} onChange={(e) => setConsent(e.target.checked)} className="mt-1" />
            <span>{CONSENT_TEXT}</span>
          </label>
          <button type="button" disabled={!editable || !consent || saving} onClick={() => void post("/ai/ask-person", { note, consent })} className="rounded border border-border-subtle px-4 py-2 text-sm hover:bg-black/5 disabled:opacity-50">Send to our team</button>
        </div>
      )}
    </div>
  );

  const alert = error && <p role="alert" className="text-sm text-[color:var(--danger)]">{error}</p>;

  if (req.status === "reading") {
    return (
      <section className="space-y-4 rounded-lg border border-border-subtle p-5" aria-busy="true">
        <AIProgress current={0} />
        <ReadingSteps progress={ai.progress} />
        <p role="status" className="sr-only">{ai.progress || READING_STEPS[0]}</p>
        <p className="text-sm text-foreground-secondary">Small files take about a minute, large ones a few minutes. You can leave this page; we email you when it is ready to check.</p>
      </section>
    );
  }

  if (req.status === "failed") {
    return (
      <section className="space-y-4 rounded-lg border border-border-subtle p-5">
        <AIProgress current={0} />
        <p role="alert" className="text-sm text-[color:var(--danger)]">{ai.error || "We could not read your files."}</p>
        <div className="flex flex-wrap gap-2">
          <button type="button" disabled={!editable || saving} onClick={() => void post("/ai/start", { consent: true, about: ai.about })} className="rounded bg-[color:var(--moss-700)] px-5 py-2 text-sm font-medium text-white disabled:opacity-50">Try again</button>
          <button type="button" disabled={!editable || saving} onClick={() => void startOver()} className="rounded border border-border-subtle px-4 py-2 text-sm hover:bg-black/5 disabled:opacity-50">Start over with new files</button>
        </div>
        {alert}
        {askPerson}
        {dialog}
      </section>
    );
  }

  if (req.status === "creating") {
    return (
      <section className="space-y-4 rounded-lg border border-border-subtle p-5" aria-busy="true">
        <AIProgress current={2} />
        <p role="status" className="text-sm text-foreground">{ai.progress || "Creating your store"}…</p>
        <p className="text-sm text-foreground-secondary">Adding products and photos can take a few minutes. You can leave this page; we email you when it is done.</p>
      </section>
    );
  }

  if (req.status === "completed") {
    const steps = ai.report?.Steps ?? [];
    const label = (step: string, n: number) => {
      const l = (STEP_LABELS[step] ?? step).toLowerCase();
      return n === 1 ? l.replace(/ies$/, "y").replace(/s$/, "") : l;
    };
    const list = (xs: string[]) => (xs.length < 2 ? xs.join("") : `${xs.slice(0, -1).join(", ")} and ${xs[xs.length - 1]}`);
    // Stock is set to the file's numbers whether or not the variant had stock, so it is never "added".
    const set = steps.find((x) => x.step === "stock")?.created ?? 0;
    const added = steps.filter((x) => x.created > 0 && x.step !== "stock").map((x) => `${x.created} ${label(x.step, x.created)}`);
    const kept = steps.filter((x) => x.already_there > 0).map((x) => `${x.already_there} ${label(x.step, x.already_there)}`);
    const notAdded = steps.flatMap((x) => x.skipped ?? []);
    const paused = steps.find((x) => x.step === "discounts")?.created ?? 0;
    return (
      <section className="space-y-4 rounded-lg border border-border-subtle p-5">
        <AIProgress current={3} />
        <h2 className="font-serif text-lg font-medium text-foreground">Your store is set up</h2>
        <p className="text-sm text-foreground">
          {added.length > 0 ? `Added ${list(added)}.` : set > 0 ? "Nothing new to add." : "Nothing new to add: everything was already in your store."}
          {set > 0 && ` Set ${set} ${label("stock", set)} to the numbers in your file.`}
        </p>
        {kept.length > 0 && <p className="text-sm text-foreground-secondary">Already in your store and kept as it was: {list(kept)}.</p>}
        {paused > 0 && <p className="text-sm text-foreground">Your {paused === 1 ? "discount code is" : `${paused} discount codes are`} paused. Check {paused === 1 ? "it" : "them"}, then turn {paused === 1 ? "it" : "them"} on in <Link href="/marketing/coupons" className="text-[color:var(--moss-700)] underline">Coupons</Link>.</p>}
        {notAdded.length > 0 && (
          <div className="text-sm text-foreground-secondary">
            <p>Not added from your files:</p>
            <ul className="mt-1 list-disc space-y-1 pl-5">
              {notAdded.map((s) => <li key={s}>{s}</li>)}
            </ul>
          </div>
        )}
        <p className="text-sm text-foreground-secondary">Next: <Link href="/products" className="text-[color:var(--moss-700)] underline">review your products</Link>, then set up <Link href="/settings/payments" className="text-[color:var(--moss-700)] underline">payments</Link> and <Link href="/settings/shipping" className="text-[color:var(--moss-700)] underline">shipping</Link>.</p>
        {editable && onAgain && (
          <button type="button" onClick={onAgain} className="rounded border border-border-subtle px-4 py-2 text-sm font-medium text-foreground">
            Add more from files
          </button>
        )}
      </section>
    );
  }

  // ready_to_check: what we found, what needs the seller, the pages, then Create.
  const issues = ai.plan?.issues?.length ?? 0;
  const empty = (ai.plan?.products?.length ?? 0) === 0;
  const blocked = [
    issues > 0 ? `${issues} ${issues === 1 ? "item needs" : "items need"} you` : "",
    empty ? "No products to add" : "",
    ...unfilled.map((p) => { const n = blanks(p.body).length; return `Fill in ${n} ${n === 1 ? "blank" : "blanks"} on ${p.title}`; }),
  ].filter(Boolean);
  return (
    <section className="space-y-5">
      <div className="space-y-3 rounded-lg border border-border-subtle p-5">
        <AIProgress current={1} />
        <p className="text-sm text-foreground-secondary">Nothing is added to your store until you press Create.</p>
        {ai.error && <p role="alert" className="text-sm text-[color:var(--danger)]">{ai.error}</p>}
        {ai.plan && <AISetupCheck ai={ai} editable={editable} saving={saving} onChange={(plan: SetupPlan) => void post("/ai/plan", plan, "PUT")} />}
      </div>
      {ai.pages && (pageList.length > 0 || ai.pages.error) && (
        <AISetupPages
          pages={ai.pages}
          productCount={ai.plan?.products?.length ?? 0}
          editable={editable}
          saving={saving}
          onSave={(page) => void post("/ai/pages", { pages: [page] }, "PUT")}
        />
      )}
      {alert}
      <div className="sticky bottom-0 z-10 flex flex-wrap items-center gap-3 border-t border-[color:var(--ink-900)]/10 bg-[color:var(--paper-200)] py-3 pb-[calc(0.75rem+env(safe-area-inset-bottom))]">
        <button type="button" disabled={!editable || saving || blocked.length > 0} onClick={() => void create()} className="rounded bg-[color:var(--moss-700)] px-5 py-2 text-sm font-medium text-white disabled:opacity-50">
          Create my store
        </button>
        {blocked.map((b) => <span key={b} className="text-sm text-foreground-secondary">{b}</span>)}
        <button type="button" disabled={!editable || saving} onClick={() => void startOver()} className="ml-auto text-sm text-foreground-secondary underline disabled:opacity-50">Start over</button>
      </div>
      {askPerson}
      {dialog}
    </section>
  );
}
