"use client";

import { useState } from "react";

import { blanks, fillBlanks, type PageDraft, type PagesState } from "@/lib/assistedOnboarding";

const MAX_TITLE = 60;
const MAX_BODY = 20_000;

type Save = (page: Pick<PageDraft, "slug" | "status" | "replace" | "title" | "body">) => void;

/** A ticked page goes live on Create; a draft is ticked until the seller unticks it. */
export const isPublished = (p: PageDraft) => p.status !== "skipped";

/** The AI's page drafts, on the check screen: tick to publish, fill the blanks, edit if wanted. */
export function AISetupPages({ pages, productCount, editable, saving, onSave }: { pages: PagesState; productCount: number; editable: boolean; saving: boolean; onSave: Save }) {
  const list = pages.pages ?? [];
  const seoCount = Object.keys(pages.product_seo ?? {}).length;
  return (
    <section aria-labelledby="ai-pages" className="space-y-3 rounded-lg border border-border-subtle p-5">
      <h2 id="ai-pages" className="font-serif text-lg font-medium text-foreground">Your store pages</h2>
      <p className="text-sm text-foreground-secondary">
        Ticked pages go live when you press Create. AI wrote them from your files and answers; they are not legal advice, so read them or have your lawyer check the policies.
      </p>
      {pages.error && <p className="text-sm text-foreground-secondary">{pages.error}</p>}
      {list.length === 0 && !pages.error && <p className="text-sm text-foreground-secondary">We did not draft any pages. You can write them in Settings › Pages.</p>}
      <ul className="divide-y divide-border-subtle">
        {list.map((p) => <PageRow key={p.slug} page={p} editable={editable && !saving} onSave={onSave} />)}
      </ul>
      {seoCount > 0 && (
        <p className="text-sm text-foreground-secondary">
          Search descriptions written for {seoCount} of {productCount} {productCount === 1 ? "product" : "products"}. We only add them where a product has none.
        </p>
      )}
    </section>
  );
}

function PageRow({ page, editable, onSave }: { page: PageDraft; editable: boolean; onSave: Save }) {
  const [editing, setEditing] = useState(false);
  const [title, setTitle] = useState(page.title);
  const [body, setBody] = useState(page.body);
  const [filled, setFilled] = useState<Record<string, string>>({});
  const isReturns = page.slug === "returns";
  const open = blanks(page.body);
  const on = isPublished(page);
  const save = (over: Partial<Pick<PageDraft, "status" | "replace" | "title" | "body">>) =>
    onSave({ slug: page.slug, status: page.status, replace: !!page.replace, title: page.title, body: page.body, ...over });
  // A page with blanks left stays a draft; the server refuses to approve one.
  const statusFor = (b: string) => (blanks(b).length > 0 ? "draft" : "approved");

  return (
    <li className="space-y-2 py-3">
      <div className="flex flex-wrap items-center gap-3">
        <label className="flex items-center gap-2">
          <input
            type="checkbox"
            checked={on}
            disabled={!editable}
            aria-label={`Publish ${page.title}`}
            onChange={(e) => save({ status: e.target.checked ? statusFor(page.body) : "skipped" })}
          />
          <span className="font-medium text-foreground">{page.title}</span>
        </label>
        <span className="text-sm text-foreground-tertiary">
          {!on ? "Not published" : open.length > 0 ? `${open.length} ${open.length === 1 ? "blank" : "blanks"} to fill in` : "Ready"}
        </span>
        {!editing && (
          <button type="button" aria-label={`Edit ${page.title}`} disabled={!editable} onClick={() => setEditing(true)} className="ml-auto text-sm text-foreground-secondary underline disabled:opacity-50">
            Edit
          </button>
        )}
      </div>

      {page.exists && on && (
        <label className="flex items-start gap-2 text-sm text-foreground-secondary">
          <input type="checkbox" checked={!!page.replace} disabled={!editable} onChange={(e) => save({ replace: e.target.checked })} className="mt-1" aria-label={isReturns ? "Replace my return policy" : `Replace my ${page.title} page`} />
          <span>{isReturns ? "You already have a return policy." : "You already have this page."} We keep yours unless you tick Replace.</span>
        </label>
      )}

      {on && !editing && open.length > 0 && (
        <div className="space-y-2 rounded-lg bg-[color:var(--moss-700)]/5 p-3">
          <div className="grid gap-2 sm:grid-cols-2">
            {open.map((b) => {
              const label = b.slice(1, -1);
              return (
                <label key={b} className="block text-sm">
                  <span className="text-foreground-secondary">{label[0]?.toUpperCase() + label.slice(1)}</span>
                  <input
                    aria-label={`${label}, in ${page.title}`}
                    value={filled[b] ?? ""}
                    disabled={!editable}
                    onChange={(e) => setFilled((f) => ({ ...f, [b]: e.target.value }))}
                    className="mt-1 w-full rounded border border-border-subtle px-2 py-1"
                  />
                </label>
              );
            })}
          </div>
          <button
            type="button"
            aria-label={`Save ${page.title}`}
            disabled={!editable || !Object.values(filled).some((v) => v.trim())}
            onClick={() => {
              const b = fillBlanks(page.body, filled);
              save({ body: b, status: statusFor(b) });
              setFilled({});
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
            <input value={title} maxLength={MAX_TITLE} onChange={(e) => setTitle(e.target.value)} className="mt-1 w-full rounded border border-border-subtle p-2" />
          </label>
          <label className="block text-sm">
            <span className="text-foreground-secondary">{isReturns ? "Text (plain text)" : "Text (markdown)"}</span>
            <textarea aria-label={`Text of ${page.title}`} value={body} maxLength={MAX_BODY} rows={12} onChange={(e) => setBody(e.target.value)} className="mt-1 w-full rounded border border-border-subtle p-2 font-mono text-xs" />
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
