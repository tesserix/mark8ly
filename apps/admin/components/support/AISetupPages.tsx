"use client";

import Link from "next/link";
import { useId, useState } from "react";

import { blankField, blanks, blankValue, fillBlanks, type PageDraft, type PagesState } from "@/lib/assistedOnboarding";

const MAX_TITLE = 60;
const MAX_BODY = 20_000;

type Save = (page: Pick<PageDraft, "slug" | "status" | "replace" | "title" | "body">) => void;

/** A ticked page is added on Create; a draft is ticked until the seller unticks it. */
export const isPublished = (p: PageDraft) => p.status !== "skipped";
/** Create adds the page (new, or Replace ticked); otherwise the store's own page is kept. */
export const isAdded = (p: PageDraft) => isPublished(p) && (!p.exists || !!p.replace);

/** The AI's page drafts on the check screen: tick to add, fill the blanks, edit if wanted. */
export function AISetupPages({ pages, productCount, currency, later, editable, saving, onSave }: {
  pages: PagesState; productCount: number; currency: string; later?: boolean; editable: boolean; saving: boolean; onSave: Save;
}) {
  // A later run only offers pages the store does not have yet; its own pages stay as they are.
  const list = (pages.pages ?? []).filter((p) => !later || !p.exists);
  const seoCount = Object.keys(pages.product_seo ?? {}).length;
  return (
    <section aria-labelledby="ai-pages" className="space-y-3 rounded-lg border border-border-subtle p-5">
      <h2 id="ai-pages" className="font-serif text-lg font-medium text-foreground">Your pages</h2>
      {list.length > 0 && (
        <p className="text-sm text-foreground-secondary">
          AI drafted these from your files and answers. Read them before you create your store; they are not legal advice. Untick a page to leave it out.
        </p>
      )}
      {pages.error && <p className="text-sm text-foreground-secondary">{pages.error}</p>}
      {list.length === 0 && !pages.error && (
        <p className="text-sm text-foreground-secondary">
          {later ? "Your pages are kept as they are. " : "We did not draft any pages. "}
          <Link href="/settings/pages" className="text-[color:var(--moss-700)] underline">Edit them in Settings › Pages</Link>
        </p>
      )}
      <ul className="divide-y divide-border-subtle">
        {list.map((p) => <PageRow key={p.slug} page={p} currency={currency} editable={editable && !saving} onSave={onSave} />)}
      </ul>
      {list.some((p) => isAdded(p) && blanks(p.body).length > 0) && (
        <p className="text-sm text-foreground-secondary">A page with blanks left is saved as a draft. You can finish it later in Settings › Pages.</p>
      )}
      {seoCount > 0 && (
        <p className="text-sm text-foreground-secondary">
          Search descriptions written for {seoCount} of {productCount} {productCount === 1 ? "product" : "products"}. We only add them where a product has none.
        </p>
      )}
    </section>
  );
}

function Status({ page }: { page: PageDraft }) {
  const n = blanks(page.body).length;
  const [text, tone] = !isPublished(page)
    ? ["Left out", "bg-black/5 text-foreground-secondary"]
    : !isAdded(page)
      ? ["Keeping your existing page", "bg-black/5 text-foreground-secondary"]
      : n > 0
        ? [`Saved as draft · ${n} ${n === 1 ? "blank" : "blanks"} left`, "bg-[#fff3d6] text-[#7a4f00]"]
        : ["Added", "bg-[color:var(--moss-700)]/10 text-[color:var(--moss-700)]"];
  return <span className={`rounded-full px-2 py-0.5 text-xs ${tone}`}>{text}</span>;
}

function PageRow({ page, currency, editable, onSave }: { page: PageDraft; currency: string; editable: boolean; onSave: Save }) {
  const id = useId();
  const [editing, setEditing] = useState(false);
  const [title, setTitle] = useState(page.title);
  const [body, setBody] = useState(page.body);
  const [filled, setFilled] = useState<Record<string, string>>({});
  const [suggested, setSuggested] = useState<Record<string, boolean>>({});
  const [free, setFree] = useState<Record<string, boolean>>({});
  const isReturns = page.slug === "returns";
  const open = blanks(page.body);
  const save = (over: Partial<Pick<PageDraft, "status" | "replace" | "title" | "body">>) =>
    onSave({ slug: page.slug, status: page.status, replace: !!page.replace, title: page.title, body: page.body, ...over });
  // A page with blanks left stays a draft; the server refuses to approve one.
  const statusFor = (b: string) => (blanks(b).length > 0 ? "draft" : "approved");
  const valueOf = (b: string) => (free[b] ? "free" : blankValue(filled[b] ?? "", blankField(b, currency)));
  const anyFilled = open.some((b) => valueOf(b) !== "");
  const label = (b: string) => { const t = b.slice(1, -1); return (t[0]?.toUpperCase() ?? "") + t.slice(1); };

  return (
    <li role="group" aria-labelledby={`${id}-t`} className="space-y-2 py-3">
      <div className="flex flex-wrap items-center gap-3">
        <input
          type="checkbox"
          checked={isPublished(page)}
          disabled={!editable}
          aria-label={`Add ${page.title}`}
          onChange={(e) => save({ status: e.target.checked ? statusFor(page.body) : "skipped" })}
        />
        <span id={`${id}-t`} className="font-medium text-foreground">{page.title}</span>
        <Status page={page} />
        {!editing && (
          <button type="button" aria-label={`Edit ${page.title}`} disabled={!editable} onClick={() => setEditing(true)} className="ml-auto min-h-6 text-sm text-foreground-secondary underline disabled:opacity-50">
            Edit
          </button>
        )}
      </div>

      {page.exists && isPublished(page) && (
        <div className="flex flex-wrap items-center gap-2 text-sm">
          <input id={`${id}-rep`} type="checkbox" checked={!!page.replace} disabled={!editable} onChange={(e) => save({ replace: e.target.checked })} aria-describedby={`${id}-rep-h`} />
          <label htmlFor={`${id}-rep`} className="text-foreground-secondary">{isReturns ? "Replace my current returns page" : `Replace my current ${page.title} page`}</label>
          <span id={`${id}-rep-h`} className="text-xs text-foreground-secondary">Unticked, we keep yours.</span>
        </div>
      )}

      {isAdded(page) && !editing && open.length > 0 && (
        <div className="space-y-3 rounded-lg bg-[color:var(--moss-700)]/5 p-3">
          <div className="grid gap-3 sm:grid-cols-2">
            {open.map((b, i) => {
              const f = blankField(b, currency);
              const fid = `${id}-b${i}`;
              const unit = f.money ? `${f.prefix}, in ${currency}` : f.unit;
              return (
                <div key={b} className="text-sm">
                  <label htmlFor={fid} className="block text-foreground-secondary">{label(b)}</label>
                  <div className={`mt-1 flex items-center overflow-hidden rounded border border-[#8f8c80] focus-within:outline focus-within:outline-2 focus-within:outline-[color:var(--moss-700)] ${free[b] ? "bg-black/5" : "bg-white"}`}>
                    {f.prefix && <span aria-hidden className="pl-2 text-foreground-secondary">{f.prefix}</span>}
                    <input
                      id={fid}
                      value={free[b] ? "" : filled[b] ?? ""}
                      disabled={!editable || !!free[b]}
                      inputMode={f.money ? "decimal" : undefined}
                      aria-describedby={unit ? `${fid}-u` : undefined}
                      onChange={(e) => { const v = e.target.value; setFilled((x) => ({ ...x, [b]: v })); setSuggested((x) => ({ ...x, [b]: false })); }}
                      className="w-full bg-transparent px-2 py-1.5 outline-none"
                    />
                    {unit && <span id={`${fid}-u`} className={f.money ? "sr-only" : "whitespace-nowrap pr-2 text-foreground-secondary"}>{unit}</span>}
                  </div>
                  {f.money && (
                    <label className="mt-1 flex items-center gap-2 text-xs text-foreground-secondary">
                      <input type="checkbox" checked={!!free[b]} disabled={!editable} onChange={(e) => { const v = e.target.checked; setFree((x) => ({ ...x, [b]: v })); }} />
                      Free shipping
                    </label>
                  )}
                  {suggested[b] ? (
                    <span className="mt-1 inline-block rounded bg-[#fff3d6] px-1.5 text-xs text-[#7a4f00]">Suggested. Check it fits your shop.</span>
                  ) : f.suggest && !free[b] ? (
                    <button type="button" disabled={!editable} onClick={() => { setFilled((x) => ({ ...x, [b]: f.suggest! })); setSuggested((x) => ({ ...x, [b]: true })); }} className="mt-1 min-h-6 text-xs text-[color:var(--moss-700)] underline disabled:opacity-50">
                      Use {f.suggest}{f.unit ? ` ${f.unit}` : ""}
                    </button>
                  ) : null}
                  {f.money && <p className="mt-1 text-xs text-foreground-secondary">This only changes the page text. Set what checkout charges in <Link href="/settings/shipping" className="underline">Settings › Shipping</Link>.</p>}
                </div>
              );
            })}
          </div>
          <button
            type="button"
            aria-label={`Save ${page.title}`}
            disabled={!editable || !anyFilled}
            onClick={() => {
              const values = Object.fromEntries(open.map((b) => [b, valueOf(b)]));
              const next = fillBlanks(page.body, values);
              save({ body: next, status: statusFor(next) });
              setFilled({}); setSuggested({}); setFree({});
            }}
            className="rounded bg-[color:var(--moss-700)] px-3 py-1 text-sm text-white disabled:opacity-50"
          >
            Save
          </button>
        </div>
      )}

      {editing && (
        <div className="space-y-2">
          <label className="block text-sm">
            <span className="text-foreground-secondary">Title</span>
            <input value={title} maxLength={MAX_TITLE} onChange={(e) => setTitle(e.target.value)} className="mt-1 w-full rounded border border-border-subtle bg-white p-2" />
          </label>
          <label className="block text-sm">
            <span className="text-foreground-secondary">{isReturns ? "Text (plain text)" : "Text (markdown)"}</span>
            <textarea aria-label={`Text of ${page.title}`} value={body} maxLength={MAX_BODY} rows={12} onChange={(e) => setBody(e.target.value)} className="mt-1 w-full rounded border border-border-subtle bg-white p-2 font-mono text-xs" />
          </label>
          <div className="flex gap-3 text-sm">
            <button
              type="button"
              aria-label={`Save ${page.title}`}
              disabled={!editable || !title.trim() || !body.trim()}
              onClick={() => { save({ title, body, status: statusFor(body) }); setEditing(false); }}
              className="rounded bg-[color:var(--moss-700)] px-3 py-1 text-white disabled:opacity-50"
            >
              Save
            </button>
            <button type="button" onClick={() => { setTitle(page.title); setBody(page.body); setEditing(false); }} className="text-foreground-secondary underline">Cancel</button>
          </div>
        </div>
      )}
    </li>
  );
}
