"use client";

import { useState } from "react";

import { StatusBadge } from "@/components/ui/StatusBadge";
import type { PageDraft, PagesState } from "@/lib/assistedOnboarding";

const MAX_TITLE = 60;
const MAX_BODY = 20_000;

type Save = (page: Pick<PageDraft, "slug" | "status" | "replace" | "title" | "body">) => void;

/** Step 3: the AI's page drafts and SEO. The seller approves, edits or skips each page. */
export function AISetupPages({ pages, productCount, editable, saving, onSave }: { pages: PagesState; productCount: number; editable: boolean; saving: boolean; onSave: Save }) {
  const list = pages.pages ?? [];
  const seoCount = Object.keys(pages.product_seo ?? {}).length;
  return (
    <div className="space-y-5">
      <p className="text-sm text-foreground-secondary">
        These pages are starting points written by AI from your answers, documents and website. They are not legal advice: read each one, fill in anything in [square brackets], or have your own lawyer check the policies.
      </p>
      {pages.error && <p className="text-sm text-foreground-secondary">{pages.error}</p>}
      {list.length === 0 && !pages.error && <p className="text-sm text-foreground-secondary">We did not draft any pages. You can write them in Settings › Pages.</p>}
      <ul className="space-y-3">
        {list.map((p) => (
          <PageCard key={p.slug} page={p} editable={editable && !saving} onSave={onSave} />
        ))}
      </ul>
      {(pages.store_seo?.description || seoCount > 0) && (
        <div className="space-y-2 rounded-lg border border-border-subtle p-4">
          <h3 className="text-xs uppercase tracking-wider text-foreground-tertiary">Search engines</h3>
          {pages.store_seo?.description && (
            <p className="text-sm">
              <span className="text-foreground-secondary">Store description: </span>
              {pages.store_seo.description}
            </p>
          )}
          {seoCount > 0 && (
            <p className="text-sm text-foreground-secondary">
              Search titles and descriptions for {seoCount} of {productCount} {productCount === 1 ? "product" : "products"}. We only add them where a product has none, and you can change them on each product.
            </p>
          )}
        </div>
      )}
    </div>
  );
}

function PageCard({ page, editable, onSave }: { page: PageDraft; editable: boolean; onSave: Save }) {
  const [editing, setEditing] = useState(false);
  const [title, setTitle] = useState(page.title);
  const [body, setBody] = useState(page.body);
  const [replace, setReplace] = useState(!!page.replace);
  const isReturns = page.slug === "returns";
  const save = (status: PageDraft["status"], t = page.title, b = page.body) => onSave({ slug: page.slug, status, replace, title: t, body: b });
  const badge =
    page.status === "approved" ? <StatusBadge tone="success">Approved</StatusBadge>
    : page.status === "skipped" ? <StatusBadge tone="neutral">Skipped</StatusBadge>
    : page.source === "store" ? <StatusBadge tone="info">From your store details</StatusBadge>
    : <StatusBadge tone="pending">AI draft</StatusBadge>;

  return (
    <li className="space-y-3 rounded-lg border border-border-subtle p-4">
      <div className="flex flex-wrap items-center gap-3">
        <h3 className="font-medium text-foreground">{page.title}</h3>
        {badge}
        <div className="ml-auto flex gap-3 text-sm">
          {!editing && page.status !== "approved" && (
            <button type="button" aria-label={`Approve ${page.title}`} disabled={!editable} onClick={() => save("approved")} className="rounded bg-[color:var(--moss-700)] px-3 py-1 text-white disabled:opacity-50">Approve</button>
          )}
          {!editing && (
            <button type="button" aria-label={`Edit ${page.title}`} disabled={!editable} onClick={() => setEditing(true)} className="text-foreground-secondary underline disabled:opacity-50">Edit</button>
          )}
          {!editing && page.status !== "skipped" && (
            <button type="button" aria-label={`Skip ${page.title}`} disabled={!editable} onClick={() => save("skipped")} className="text-foreground-secondary underline disabled:opacity-50">Skip</button>
          )}
        </div>
      </div>
      {page.exists && (
        <label className="flex items-start gap-2 text-sm text-foreground-secondary">
          <input type="checkbox" checked={replace} disabled={!editable} onChange={(e) => {
              setReplace(e.target.checked);
              // A decided page has no Approve button left to carry the choice: save it now.
              if (page.status !== "draft") onSave({ slug: page.slug, status: page.status, replace: e.target.checked, title: page.title, body: page.body });
            }} className="mt-1" aria-label={isReturns ? "Replace my return policy" : `Replace my ${page.title} page`} />
          <span>{isReturns ? "You already have a return policy." : "You already have this page."} We keep yours unless you tick Replace.</span>
        </label>
      )}
      {editing ? (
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
            <button type="button" aria-label={`Save and approve ${page.title}`} disabled={!editable || !title.trim() || !body.trim()} onClick={() => { save("approved", title, body); setEditing(false); }} className="rounded bg-[color:var(--moss-700)] px-3 py-1 text-white disabled:opacity-50">Save and approve</button>
            <button type="button" onClick={() => { setTitle(page.title); setBody(page.body); setEditing(false); }} className="text-foreground-secondary underline">Cancel</button>
          </div>
        </div>
      ) : (
        <p className="line-clamp-4 whitespace-pre-line text-sm text-foreground-secondary">{page.body}</p>
      )}
    </li>
  );
}
