"use client";

import Link from "next/link";
import { useRef, useState } from "react";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@tesserix/web";

import { uploadMediaFile } from "@/components/products/media/mediaUploadClient";
import { filesFromDrop } from "@/components/support/AssistedSetupClient";
import { matchPhoto } from "@/lib/assistedOnboarding";

const ACCEPTED = ["image/jpeg", "image/png", "image/webp"];
const SKIP = "__skip";

export interface PhotoProduct { id: string; title: string; handle: string; photos: number }
interface Row { key: string; file: File; path: string; productId?: string; matched: boolean }

const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;

/** Photos for products the store already has: matched by file or folder name, any match can be changed. Free: no AI. */
export function AddPhotosClient({ storeId, products, upload = uploadMediaFile }: {
  storeId: string; products: PhotoProduct[]; upload?: typeof uploadMediaFile;
}) {
  const [rows, setRows] = useState<Row[]>([]);
  const [rejected, setRejected] = useState<string[]>([]);
  const [failed, setFailed] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState<string | null>(null);
  const [dragging, setDragging] = useState(false);
  const input = useRef<HTMLInputElement>(null);

  function add(files: File[]) {
    const bad: string[] = [];
    const next: Row[] = [];
    for (const file of files) {
      if (file.name.startsWith(".")) continue;
      if (!ACCEPTED.includes(file.type)) { bad.push(`${file.name}: use jpg, png or webp`); continue; }
      const path = file.webkitRelativePath || file.name;
      const productId = matchPhoto(path, products);
      next.push({ key: `${path}:${file.size}:${file.lastModified}`, file, path, productId, matched: !!productId });
    }
    setRejected(bad);
    setDone(null);
    setFailed([]);
    setRows((r) => [...r.filter((x) => !next.some((n) => n.key === x.key)), ...next]);
  }

  const ready = rows.filter((r) => r.productId);
  const matched = rows.filter((r) => r.matched && r.productId);
  const unmatched = rows.filter((r) => !r.matched);
  const titleOf = (id: string) => products.find((p) => p.id === id)?.title ?? "";

  async function addAll() {
    setBusy(true);
    const next = new Map(products.map((p) => [p.id, p.photos]));
    const errors: string[] = [];
    const ok: Row[] = [];
    for (const r of ready) {
      const position = next.get(r.productId!) ?? 0;
      try {
        await upload({ storeId, productId: r.productId!, file: r.file, position });
        next.set(r.productId!, position + 1);
        ok.push(r);
      } catch (e) {
        errors.push(`${r.file.name}: ${e instanceof Error ? e.message : "The upload didn't go through. Please try again."}`);
      }
    }
    setBusy(false);
    setFailed(errors);
    setRows((rs) => rs.filter((r) => !ok.includes(r)));
    if (ok.length > 0) setDone(`Added ${plural(ok.length, "photo")} to ${plural(new Set(ok.map((r) => r.productId)).size, "product")}.`);
  }

  return (
    <div className="space-y-6">
      <div
        onDragOver={(e) => { e.preventDefault(); setDragging(true); }}
        onDragLeave={() => setDragging(false)}
        onDrop={(e) => { e.preventDefault(); setDragging(false); if (!busy) void filesFromDrop(e.dataTransfer).then(add); }}
        className={`rounded-lg border-2 border-dashed p-6 text-center ${dragging ? "border-[color:var(--moss-700)] bg-[color:var(--moss-700)]/5" : "border-border-subtle"}`}
      >
        <p className="font-medium text-foreground">Drop your photos or a folder here</p>
        <p className="mt-1 text-sm text-foreground-secondary">
          Name each photo after its product, like <code>linen-apron-1.jpg</code>, or put them in a folder named after it. jpg, png or webp. Photos are not sent to AI.
        </p>
        <button type="button" disabled={busy} onClick={() => input.current?.click()} className="mt-3 rounded border border-border-subtle bg-white px-4 py-2 text-sm hover:bg-black/5 disabled:opacity-50">Choose photos</button>
        <input ref={input} type="file" multiple accept={ACCEPTED.join(",")} hidden onChange={(e) => { add(Array.from(e.target.files ?? [])); e.target.value = ""; }} />
      </div>

      {[...rejected, ...failed].length > 0 && (
        <div role="alert" className="space-y-1 text-sm text-[color:var(--danger)]">
          {[...rejected, ...failed].map((m) => <p key={m}>{m}</p>)}
        </div>
      )}
      {done && <p role="status" className="text-sm text-foreground">{done} <Link href="/products" className="text-[color:var(--moss-700)] underline">See your products</Link></p>}

      {matched.length > 0 && (
        <section aria-labelledby="matched" className="space-y-2">
          <h2 id="matched" className="font-medium text-foreground">{plural(matched.length, "photo")} matched to {plural(new Set(matched.map((r) => r.productId)).size, "product")}</h2>
          <ul className="divide-y divide-border-subtle rounded-lg border border-border-subtle text-sm">
            {matched.map((r) => (
              <li key={r.key} className="flex items-center justify-between gap-3 px-4 py-2">
                <span className="truncate">{r.path}</span>
                <span className="text-foreground-secondary">{titleOf(r.productId!)}</span>
              </li>
            ))}
          </ul>
        </section>
      )}

      {unmatched.length > 0 && (
        <section aria-labelledby="unmatched" className="space-y-2">
          <h2 id="unmatched" className="font-medium text-foreground">{plural(unmatched.length, "photo")} with no matching product</h2>
          <p className="text-sm text-foreground-secondary">Not added unless you pick a product</p>
          <ul className="divide-y divide-border-subtle rounded-lg border border-border-subtle text-sm">
            {unmatched.map((r) => (
              <li key={r.key} className="flex items-center justify-between gap-3 px-4 py-2">
                <span className="truncate">{r.path}</span>
                <div className="w-56">
                  <Select value={r.productId ?? SKIP} onValueChange={(v) => setRows((rs) => rs.map((x) => (x.key === r.key ? { ...x, productId: v === SKIP ? undefined : v } : x)))} disabled={busy}>
                    <SelectTrigger aria-label={`Product for ${r.path}`}><SelectValue /></SelectTrigger>
                    <SelectContent>
                      <SelectItem value={SKIP}>Don&apos;t add</SelectItem>
                      {products.map((p) => <SelectItem key={p.id} value={p.id}>{p.title}</SelectItem>)}
                    </SelectContent>
                  </Select>
                </div>
              </li>
            ))}
          </ul>
        </section>
      )}

      {rows.length > 0 && (
        <button type="button" disabled={busy || ready.length === 0} onClick={() => void addAll()} className="rounded bg-[color:var(--moss-700)] px-5 py-2 text-sm font-medium text-white disabled:opacity-50">
          {busy ? "Adding…" : `Add ${plural(ready.length, "photo")}`}
        </button>
      )}
    </div>
  );
}
