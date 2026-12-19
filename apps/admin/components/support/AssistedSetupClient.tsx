"use client";

import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";

import { useConfirm } from "@/components/ui/ConfirmDialog";
import { UploadProgress, type UploadJob } from "@/components/ui/UploadProgress";
import { putWithProgress } from "@/lib/putWithProgress";
import { UploadError, parseRetryAfter, withRetry } from "@/lib/uploadRetry";
import {
  ARCHIVE_DAYS,
  CONSENT_TEXT,
  MAX_NOTE_CHARS,
  RETAIN_DAYS,
  TEMPLATE_FILES,
  formatBytes,
  planDataFiles,
  planImageFiles,
  type AssistedRequest,
  type PlanResult,
  type PlannedFile,
} from "@/lib/assistedOnboarding";

interface Props {
  storeId: string;
  editable: boolean;
}

type Job = UploadJob;

const CONCURRENCY = 6;

function RetentionNotice() {
  return (
    <section aria-labelledby="retention-h" className="rounded-lg border border-border-subtle bg-[color:var(--moss-700)]/5 p-5">
      <h2 id="retention-h" className="font-serif text-lg font-medium text-foreground">
        What happens to the files you share
      </h2>
      <ol className="mt-3 space-y-2 text-sm text-foreground-secondary">
        <li><strong>While your request is open:</strong> only the Mark8ly pre-sales and support team can download your files, to set up your store.</li>
        <li><strong>When setup is marked complete:</strong> team access ends automatically.</li>
        <li><strong>Next {RETAIN_DAYS} days:</strong> your files are kept in case we need to re-check the setup with you.</li>
        <li><strong>Following {ARCHIVE_DAYS} days:</strong> they are archived, hidden from you and from the team.</li>
        <li><strong>After that:</strong> everything is permanently deleted. Drafts you never send are deleted after {RETAIN_DAYS} days of inactivity.</li>
      </ol>
      <p className="mt-3 text-xs text-foreground-tertiary">
        Do not include payment or bank details, card numbers, passwords or API keys. You set up payments and shipping yourself.
      </p>
    </section>
  );
}

type ApiResult<T> = { ok: true; data: T } | { ok: false; message: string; status: number; retryAfterMs: number };

async function api<T>(storeId: string, path: string, init?: RequestInit): Promise<ApiResult<T>> {
  let res: Response;
  try {
    res = await fetch(`/api/admin/stores/${storeId}/assisted-onboarding${path}`, { ...init, headers: { "Content-Type": "application/json" } });
  } catch {
    return { ok: false, message: "Network error. Please check your connection.", status: 0, retryAfterMs: 0 };
  }
  if (res.status === 204) return { ok: true, data: undefined as T };
  const body = await res.json().catch(() => null);
  if (!res.ok) return { ok: false, message: body?.message ?? "Something went wrong. Please try again.", status: res.status, retryAfterMs: parseRetryAfter(res.headers.get("Retry-After")) };
  return { ok: true, data: (body?.data ?? body) as T };
}

function unwrap<T>(r: ApiResult<T>): T {
  if (r.ok) return r.data;
  throw new UploadError(r.message, r.status, r.retryAfterMs);
}

export function AssistedSetupClient({ storeId, editable }: Props) {
  const [req, setReq] = useState<AssistedRequest | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [jobs, setJobs] = useState<Job[]>([]);
  const [rejected, setRejected] = useState<PlanResult["rejected"]>([]);
  const [note, setNote] = useState("");
  const [consent, setConsent] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [sent, setSent] = useState(false);
  const planned = useRef(new Map<string, PlannedFile>());
  const [error, setError] = useState<string | null>(null);
  const { confirm, dialog } = useConfirm();
  const dataInput = useRef<HTMLInputElement>(null);
  const imageInput = useRef<HTMLInputElement>(null);

  const refresh = useCallback(async () => {
    const r = await api<AssistedRequest>(storeId, "");
    if (r.ok) setReq(r.data);
    else setLoadError(r.message);
  }, [storeId]);

  useEffect(() => { void refresh(); }, [refresh]);

  const uploading = jobs.some((j) => j.state !== "done" && j.state !== "failed");
  useEffect(() => {
    if (!uploading) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [uploading]);

  const setJob = (path: string, patch: Partial<Job>) =>
    setJobs((all) => all.map((j) => (j.path === path ? { ...j, ...patch } : j)));

  // Rate-limit hits pause every worker, so retries do not pile onto an already throttled tenant.
  const pausedUntil = useRef(0);

  async function uploadOne(p: PlannedFile) {
    setJob(p.path, { state: "uploading", loaded: 0, error: undefined, attempt: 1 });
    try {
      await withRetry(
        async (attempt) => {
          const wait = pausedUntil.current - Date.now();
          if (wait > 0) await new Promise((r) => setTimeout(r, wait));
          setJob(p.path, { state: "uploading", loaded: 0, attempt });
          // Each attempt re-prepares: the path upsert is idempotent and yields a fresh signed URL.
          const prep = unwrap(await api<{ file: { id: string }; upload_url: string }>(storeId, "/uploads", {
            method: "POST",
            body: JSON.stringify({ path: p.path, content_type: p.contentType, size_bytes: p.file.size }),
          }));
          await putWithProgress(prep.upload_url, p.file, p.contentType, (loaded) => setJob(p.path, { loaded }));
          setJob(p.path, { state: "finalizing", loaded: p.file.size });
          unwrap(await api(storeId, `/uploads/${prep.file.id}/complete`, { method: "POST", body: "{}" }));
        },
        {
          onRetry: (attempt, err, waitMs) => {
            if (err.status === 429) pausedUntil.current = Math.max(pausedUntil.current, Date.now() + waitMs);
            setJob(p.path, { state: "retrying", attempt, loaded: 0 });
          },
        },
      );
      setJob(p.path, { state: "done", loaded: p.file.size });
    } catch (e) {
      setJob(p.path, { state: "failed", error: e instanceof Error ? e.message : "Upload failed" });
    }
  }

  async function runQueue(files: PlannedFile[]) {
    const queue = [...files];
    await Promise.all(Array.from({ length: Math.min(CONCURRENCY, queue.length) }, async () => {
      for (let p = queue.shift(); p; p = queue.shift()) await uploadOne(p);
    }));
    await refresh();
  }

  async function runUploads(plan: PlanResult) {
    setRejected(plan.rejected);
    if (plan.ok.length === 0) return;
    const bytes = plan.ok.reduce((n, p) => n + p.file.size, 0);
    const go = await confirm({
      title: `Upload ${plan.ok.length} ${plan.ok.length === 1 ? "file" : "files"}?`,
      message: `${formatBytes(bytes)} will be saved to your private storage. The Mark8ly team cannot see anything until you send your request.`,
      confirmLabel: "Upload",
    });
    if (!go) return;
    plan.ok.forEach((p) => planned.current.set(p.path, p));
    setJobs((prev) => [
      ...prev.filter((j) => !plan.ok.some((p) => p.path === j.path)),
      ...plan.ok.map((p) => ({ path: p.path, size: p.file.size, loaded: 0, state: "queued" as const })),
    ]);
    await runQueue(plan.ok);
  }

  async function retry(paths: string[]) {
    const files = paths.map((p) => planned.current.get(p)).filter((p): p is PlannedFile => !!p);
    setJobs((all) => all.map((j) => (paths.includes(j.path) ? { ...j, state: "queued", loaded: 0, error: undefined } : j)));
    await runQueue(files);
  }

  async function remove(id: string, path: string) {
    const go = await confirm({
      title: "Remove this file?",
      message: `${path} will be deleted from your upload. You can upload it again before you send your request.`,
      confirmLabel: "Remove",
    });
    if (!go) return;
    const r = await api(storeId, `/files/${id}`, { method: "DELETE" });
    if (!r.ok) setError(r.message);
    await refresh();
  }

  async function submit() {
    const files = req?.files.filter((f) => f.uploaded_at) ?? [];
    const go = await confirm({
      title: "Send your request to the Mark8ly team?",
      message: `${files.length} ${files.length === 1 ? "file" : "files"} (${formatBytes(files.reduce((n, f) => n + f.size_bytes, 0))}) will become available to our pre-sales and support team to set up your store. You can send one request per store and the files cannot be changed afterwards. They are kept ${RETAIN_DAYS} days after setup is complete, archived ${ARCHIVE_DAYS} more, then deleted.`,
      confirmLabel: "Send request",
    });
    if (!go) return;
    setSubmitting(true);
    setError(null);
    const r = await api<AssistedRequest>(storeId, "/submit", { method: "POST", body: JSON.stringify({ note, consent }) });
    setSubmitting(false);
    if (!r.ok) return setError(r.message);
    setJobs([]);
    planned.current.clear();
    setSent(true);
    await refresh();
  }

  if (loadError) return <p role="alert" className="text-sm text-red-700">{loadError}</p>;
  if (!req) return <p className="text-sm text-foreground-secondary">Loading…</p>;

  const open = req.status === "none" || req.status === "draft";
  const uploaded = req.files.filter((f) => f.uploaded_at);
  const busy = jobs.some((j) => j.state === "queued" || j.state === "uploading" || j.state === "retrying" || j.state === "finalizing");

  if (!open) {
    const when = (d?: string) => (d ? new Date(d).toLocaleDateString() : "");
    return (
      <div className="space-y-6">
        {sent && (
          <div role="status" className="flex items-start gap-3 rounded-lg border border-emerald-200 bg-emerald-50 p-4 text-sm text-emerald-900">
            <span aria-hidden className="mt-0.5 text-lg leading-none">✓</span>
            <span><strong>Request sent.</strong> Our pre-sales and support team has been notified and will accept it shortly. You do not need to do anything else.</span>
          </div>
        )}
        <section className="rounded-lg border border-border-subtle p-5">
          {req.status === "completed" ? (
            <>
              <h2 className="font-serif text-lg font-medium text-foreground">Your assisted setup is complete</h2>
              <p className="mt-2 text-sm text-foreground-secondary">
                Completed on {when(req.completed_at)}. The team&apos;s access to your files has ended.{" "}
                {req.files_deleted
                  ? "Your uploaded files have been permanently deleted."
                  : req.files_archived
                    ? `Your files are archived and will be permanently deleted on ${when(req.files_removed_at)}.`
                    : `Your files will be archived and permanently deleted by ${when(req.files_removed_at)}.`}
              </p>
            </>
          ) : (
            <>
              <h2 className="font-serif text-lg font-medium text-foreground">
                {req.status === "in_progress" ? "Our team accepted your request and is setting up your store" : "Waiting for our team to accept your request"}
              </h2>
              <p className="mt-2 text-sm text-foreground-secondary">
                Sent on {when(req.requested_at)}. The request stays here until our team accepts and completes it. You will not need to do anything else. Your files can no longer be changed.
              </p>
            </>
          )}
          {req.id && (
            <p className="mt-3 text-sm text-foreground-secondary">
              Request ID <code className="select-all break-all">{req.id}</code>
            </p>
          )}
          <p className="mt-3 text-sm text-foreground-secondary">
            Assisted setup is available once per store. For anything else, <Link href="/support/platform" className="text-[color:var(--moss-700)] underline">contact Support</Link>.
          </p>
        </section>
        <RetentionNotice />
      </div>
    );
  }

  return (
    <div className="space-y-8">
      <RetentionNotice />

      <section aria-labelledby="s1">
        <h2 id="s1" className="font-serif text-lg font-medium text-foreground">1. Download the workbook and fill it in</h2>
        <p className="mt-1 text-sm text-foreground-secondary">One Excel file with a tab for each part of your catalogue. Open the Start here tab first. It also works in Google Sheets.</p>
        <ul className="mt-3 divide-y divide-border-subtle rounded-lg border border-border-subtle">
          {TEMPLATE_FILES.map((t) => (
            <li key={t.file} className="flex items-center justify-between gap-4 px-4 py-3 text-sm">
              <span><span className="font-medium text-foreground">{t.label}</span> <span className="text-foreground-tertiary">· {t.hint}</span></span>
              <a href={`/templates/assisted-onboarding/${t.file}`} download className="text-[color:var(--moss-700)] underline">{t.file}</a>
            </li>
          ))}
        </ul>
      </section>

      <section aria-labelledby="s2">
        <h2 id="s2" className="font-serif text-lg font-medium text-foreground">2. Upload your filled workbook</h2>
        <p className="mt-1 text-sm text-foreground-secondary">Your filled workbook (.xlsx, or .csv files if you prefer), up to 10 MB each.</p>
        <input ref={dataInput} type="file" multiple accept=".csv,.xlsx" hidden onChange={(e) => { void runUploads(planDataFiles(Array.from(e.target.files ?? []))); e.target.value = ""; }} />
        <button type="button" disabled={!editable || busy} onClick={() => dataInput.current?.click()} className="mt-3 rounded border border-border-subtle px-4 py-2 text-sm hover:bg-black/5 disabled:opacity-50">Choose workbook</button>
      </section>

      <section aria-labelledby="s3">
        <h2 id="s3" className="font-serif text-lg font-medium text-foreground">3. Upload your images folder</h2>
        <p className="mt-1 text-sm text-foreground-secondary">
          Pick one folder containing <code>products/&lt;product-handle&gt;/1.jpg</code>, <code>categories/&lt;category-handle&gt;.jpg</code>, <code>brand/logo.png</code> and <code>storefront/hero-1.jpg</code>. jpg, png, webp or gif, up to 15 MB each.
        </p>
        <input ref={imageInput} type="file" multiple hidden {...({ webkitdirectory: "" } as Record<string, string>)} onChange={(e) => { void runUploads(planImageFiles(Array.from(e.target.files ?? []))); e.target.value = ""; }} />
        <button type="button" disabled={!editable || busy} onClick={() => imageInput.current?.click()} className="mt-3 rounded border border-border-subtle px-4 py-2 text-sm hover:bg-black/5 disabled:opacity-50">Choose images folder</button>
      </section>

      <UploadProgress jobs={jobs} onRetry={(paths) => void retry(paths)} onDismiss={() => setJobs([])} />
      {rejected.length > 0 && (
        <section aria-live="polite" className="space-y-1 text-sm">
          {rejected.map((r) => (
            <p key={r.name} role="alert" className="text-red-700">{r.name}: {r.reason}</p>
          ))}
        </section>
      )}

      {uploaded.length > 0 && (
        <section aria-labelledby="s4">
          <h2 id="s4" className="font-serif text-lg font-medium text-foreground">Uploaded ({uploaded.length})</h2>
          <ul className="mt-2 max-h-64 divide-y divide-border-subtle overflow-auto rounded-lg border border-border-subtle text-sm">
            {uploaded.map((f) => (
              <li key={f.id} className="flex items-center justify-between gap-3 px-4 py-2">
                <span className="truncate">{f.relative_path} <span className="text-foreground-tertiary">· {formatBytes(f.size_bytes)}</span></span>
                <button type="button" onClick={() => void remove(f.id, f.relative_path)} className="text-red-700 underline" aria-label={`Remove ${f.relative_path}`}>Remove</button>
              </li>
            ))}
          </ul>
        </section>
      )}

      <section aria-labelledby="s5" className="space-y-3">
        <h2 id="s5" className="font-serif text-lg font-medium text-foreground">4. Send to the Mark8ly team</h2>
        <label className="block text-sm">
          <span className="text-foreground-secondary">Anything we should know? (optional)</span>
          <textarea value={note} maxLength={MAX_NOTE_CHARS} onChange={(e) => setNote(e.target.value)} rows={3} className="mt-1 w-full rounded border border-border-subtle p-2" />
        </label>
        <label className="flex items-start gap-2 text-sm">
          <input type="checkbox" checked={consent} onChange={(e) => setConsent(e.target.checked)} className="mt-1" />
          <span>{CONSENT_TEXT}</span>
        </label>
        <p className="text-xs text-foreground-tertiary">You can send one request per store. After you send it, files cannot be changed.</p>
        {error && <p role="alert" className="text-sm text-red-700">{error}</p>}
        <button type="button" disabled={!editable || !consent || busy || submitting || (uploaded.length === 0 && note.trim() === "")} onClick={() => void submit()} className="rounded bg-[color:var(--moss-700)] px-5 py-2 text-sm font-medium text-white disabled:opacity-50">
          {submitting ? "Sending…" : "Send request"}
        </button>
      </section>
      {dialog}
    </div>
  );
}
