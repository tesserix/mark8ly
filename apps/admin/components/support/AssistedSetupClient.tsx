"use client";

import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";

import { useConfirm } from "@/components/ui/ConfirmDialog";
import { UploadProgress, type UploadJob } from "@/components/ui/UploadProgress";
import { putWithProgress } from "@/lib/putWithProgress";
import { UploadError, parseRetryAfter, withRetry } from "@/lib/uploadRetry";
import { AIProgress, AISetupFlow } from "@/components/support/AISetupFlow";
import {
  AI_CONSENT_TEXT,
  ARCHIVE_DAYS,
  CONSENT_TEXT,
  MAX_CHANGE_NOTE_CHARS,
  MAX_NOTE_CHARS,
  RETAIN_DAYS,
  TEMPLATE_FILES,
  formatBytes,
  planAIFiles,
  shownRequest,
  planDataFiles,
  planImageFiles,
  type AssistedRequest,
  type PlanResult,
  type PlannedFile,
} from "@/lib/assistedOnboarding";

interface Props {
  storeId: string;
  editable: boolean;
  /** The store's currency (ISO code), for money blanks on its pages. */
  currency?: string;
}

const MAX_AI_RUNS = 3; // aisetup.MaxAIRunsPerStore
const consentDate = (iso: string) => new Date(iso).toLocaleDateString("en-GB", { day: "numeric", month: "short", year: "numeric" });

type Job = UploadJob;

const CONCURRENCY = 6;

/** Dropped files and folders, with each file's folder path kept for photo matching. */
export async function filesFromDrop(dt: DataTransfer): Promise<File[]> {
  const entries = Array.from(dt.items ?? []).map((i) => i.webkitGetAsEntry?.()).filter((e): e is FileSystemEntry => !!e);
  if (entries.length === 0) return Array.from(dt.files);
  const out: File[] = [];
  const walk = async (e: FileSystemEntry): Promise<void> => {
    if (e.isFile) {
      const f = await new Promise<File>((ok, fail) => (e as FileSystemFileEntry).file(ok, fail));
      // Same shape as a folder pick ("Folder/sub/x.jpg"), which planAIFiles already understands.
      if (e.fullPath.split("/").length > 2) Object.defineProperty(f, "webkitRelativePath", { value: e.fullPath.slice(1) });
      out.push(f);
      return;
    }
    const reader = (e as FileSystemDirectoryEntry).createReader();
    for (;;) {
      const batch = await new Promise<FileSystemEntry[]>((ok, fail) => reader.readEntries(ok, fail));
      if (batch.length === 0) break;
      for (const c of batch) await walk(c);
    }
  };
  for (const e of entries) await walk(e);
  return out;
}

function RetentionNotice() {
  const [open, setOpen] = useState(false);
  return (
    <section aria-label="File retention" className="rounded-lg border border-border-subtle bg-[color:var(--moss-700)]/5 p-4 text-sm">
      <p className="text-foreground">
        Your files are deleted {RETAIN_DAYS + ARCHIVE_DAYS} days after setup is complete.{" "}
        <button type="button" aria-expanded={open} aria-controls="retention-details" onClick={() => setOpen((v) => !v)} className="text-[color:var(--moss-700)] underline">
          Details
        </button>
      </p>
      {open && (
        <ol id="retention-details" className="mt-3 list-decimal space-y-1 pl-5 text-foreground-secondary">
          <li>While your request is open, only the Mark8ly pre-sales and support team can download your files, to set up your store.</li>
          <li>When you approve the setup, or 7 days after it is ready for your review, team access ends.</li>
          <li>Your files are then kept for {RETAIN_DAYS} days, in case we need to re-check the setup with you.</li>
          <li>They are archived for the following {ARCHIVE_DAYS} days, hidden from you and from the team, then permanently deleted.</li>
          <li>Drafts you never send are deleted after {RETAIN_DAYS} days of inactivity.</li>
        </ol>
      )}
      <p className="mt-2 text-xs text-foreground-tertiary">Do not include payment or bank details, card numbers, passwords or API keys.</p>
    </section>
  );
}

const STEPS = ["Sent", "Accepted · setting up your store", "Review", "Complete"] as const;
const STEP_INDEX = { requested: 0, in_progress: 1, changes_requested: 1, ready_for_review: 2, completed: 3 } as const;

function Progress({ current }: { current: number }) {
  return (
    <ol aria-label="Request progress" className="flex flex-col gap-2 text-sm sm:flex-row sm:gap-6">
      {STEPS.map((label, i) => (
        <li
          key={label}
          aria-current={i === current ? "step" : undefined}
          className={i === current ? "font-medium text-foreground" : i < current ? "text-foreground-secondary" : "text-foreground-tertiary"}
        >
          <span aria-hidden>{i < current ? "✓ " : i === current ? "● " : "○ "}</span>
          {label}
          {i < current && <span className="sr-only"> (done)</span>}
        </li>
      ))}
    </ol>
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

export function AssistedSetupClient({ storeId, editable, currency = "USD" }: Props) {
  const [req, setReq] = useState<AssistedRequest | null>(null);
  // Set by "Add more from files": a completed run is then history, like an abandoned one.
  const again = useRef<string | undefined>(undefined);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [jobs, setJobs] = useState<Job[]>([]);
  const [rejected, setRejected] = useState<PlanResult["rejected"]>([]);
  const [note, setNote] = useState("");
  const [consent, setConsent] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [sent, setSent] = useState(false);
  const [changing, setChanging] = useState(false);
  const [changeNote, setChangeNote] = useState("");
  const planned = useRef(new Map<string, PlannedFile>());
  const [error, setError] = useState<string | null>(null);
  const [about, setAbout] = useState({ site_url: "", returns_rule: "", description: "" });
  const [aiConsent, setAiConsent] = useState(false);
  const [preferPerson, setPreferPerson] = useState(false);
  const [aiDetails, setAiDetails] = useState(false);
  const [dragging, setDragging] = useState(false);
  const [photosOnly, setPhotosOnly] = useState(false);
  const { confirm, dialog } = useConfirm();
  const dataInput = useRef<HTMLInputElement>(null);
  const imageInput = useRef<HTMLInputElement>(null);

  const refresh = useCallback(async () => {
    const r = await api<AssistedRequest>(storeId, "");
    if (r.ok) setReq(shownRequest(r.data, again.current));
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
      message: req?.ai_enabled
        ? `${formatBytes(bytes)} will be saved to your private storage. Nothing is read until you press Read my files.`
        : `${formatBytes(bytes)} will be saved to your private storage. The Mark8ly team cannot see anything until you send your request.`,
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

  async function approve() {
    const go = await confirm({
      title: "Approve your store setup?",
      message: "Our team's access to your files ends, and your files are deleted on the usual schedule.",
      confirmLabel: "Approve",
    });
    if (!go) return;
    await review("/approve", "{}");
  }

  async function review(path: string, body: string) {
    setSubmitting(true);
    setError(null);
    const r = await api<AssistedRequest>(storeId, path, { method: "POST", body });
    setSubmitting(false);
    if (!r.ok) return setError(r.message);
    setChanging(false);
    setChangeNote("");
    await refresh();
  }

  async function startAI() {
    setSubmitting(true);
    setError(null);
    const r = await api<AssistedRequest>(storeId, "/ai/start", { method: "POST", body: JSON.stringify({ consent: aiConsent || !!req?.ai_consented_at, about }) });
    setSubmitting(false);
    if (!r.ok) return setError(r.message);
    setJobs([]);
    planned.current.clear();
    await refresh();
  }

  const call = useCallback((path: string, init?: RequestInit) => api<unknown>(storeId, path, init), [storeId]);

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

  if (loadError) return <p role="alert" className="text-sm text-[color:var(--danger)]">{loadError}</p>;
  if (!req) return <p className="text-sm text-foreground-secondary">Loading…</p>;

  if (req.kind === "ai" && ["reading", "ready_to_check", "creating", "failed", "completed"].includes(req.status) && req.ai) {
    return (
      <AISetupFlow req={req} editable={editable} currency={currency} call={call} refresh={refresh}
        onAgain={() => { again.current = req.id ?? ""; setReq({ ...req, status: "none", files: [], ai: undefined, kind: undefined }); }} />
    );
  }

  const open = req.status === "none" || req.status === "draft";
  const ai = !!req.ai_enabled;
  const uploaded = req.files.filter((f) => f.uploaded_at);
  const busy = jobs.some((j) => j.state === "queued" || j.state === "uploading" || j.state === "retrying" || j.state === "finalizing");

  if (!open) {
    const day = (d?: string) => (d ? new Date(d).toLocaleDateString("en-GB", { day: "numeric", month: "short" }) : "");
    const full = (d?: string) => (d ? new Date(d).toLocaleDateString("en-GB", { day: "numeric", month: "short", year: "numeric" }) : "");
    const step = STEP_INDEX[req.status as keyof typeof STEP_INDEX] ?? 0;
    const status =
      req.status === "completed"
        ? `Complete ${day(req.completed_at)} · ${req.files_deleted ? "files deleted" : `files deleted by ${full(req.files_removed_at)}`}`
        : req.status === "ready_for_review"
          ? "Ready for your review"
          : req.status === "changes_requested"
            ? `Sent ${day(req.requested_at)} · our team is making your changes`
            : req.status === "in_progress"
          ? `Sent ${day(req.requested_at)} · in progress`
          : `Sent ${day(req.requested_at)} · waiting for our team to accept`;
    return (
      <div className="space-y-6">
        <section className="space-y-3 rounded-lg border border-border-subtle p-5">
          <Progress current={step} />
          <p role={sent ? "status" : undefined} className="text-sm text-foreground">{status}</p>
          {req.status === "ready_for_review" && (() => {
            const left = Math.max(0, (req.change_rounds_allowed ?? 2) - (req.change_rounds_used ?? 0));
            return (
              <div className="space-y-3">
                {req.auto_approve_at && <p className="text-sm text-foreground-secondary">Auto-approves on {full(req.auto_approve_at)}</p>}
                <div className="flex flex-wrap gap-2">
                  <button type="button" disabled={!editable || submitting} onClick={() => void approve()} className="rounded bg-[color:var(--moss-700)] px-5 py-2 text-sm font-medium text-white disabled:opacity-50">Approve</button>
                  <button type="button" disabled={!editable || submitting || left === 0} aria-expanded={changing} onClick={() => setChanging((v) => !v)} className="rounded border border-border-subtle px-4 py-2 text-sm hover:bg-black/5 disabled:opacity-50">Request changes</button>
                </div>
                <p className="text-xs text-foreground-tertiary">{left} of {req.change_rounds_allowed ?? 2} change requests left</p>
                {left === 0 && (
                  <p className="text-sm">
                    Need more changes? <Link href="/support/tickets" className="text-[color:var(--moss-700)] underline">Contact support</Link>
                  </p>
                )}
                {changing && left > 0 && (
                  <div className="space-y-2">
                    <label className="block text-sm">
                      <span className="text-foreground-secondary">What should we change?</span>
                      <textarea value={changeNote} maxLength={MAX_CHANGE_NOTE_CHARS} onChange={(e) => setChangeNote(e.target.value)} rows={3} className="mt-1 w-full rounded border border-border-subtle p-2" />
                    </label>
                    <button type="button" disabled={!editable || submitting || changeNote.trim() === ""} onClick={() => void review("/request-changes", JSON.stringify({ note: changeNote.trim() }))} className="rounded border border-border-subtle px-4 py-2 text-sm hover:bg-black/5 disabled:opacity-50">Send changes</button>
                  </div>
                )}
                {error && <p role="alert" className="text-sm text-[color:var(--danger)]">{error}</p>}
              </div>
            );
          })()}
          {req.id && (
            <p className="text-xs text-foreground-tertiary">
              Request ID <code className="select-all break-all">{req.id}</code>
            </p>
          )}
          <p className="text-sm text-foreground-secondary">
            Assisted setup is available once per store. For anything else, <Link href="/support/tickets" className="text-[color:var(--moss-700)] underline">contact Support</Link>.
          </p>
        </section>
        <RetentionNotice />
        {dialog}
      </div>
    );
  }

  if (ai) {
    const hasData = uploaded.some((f) => f.relative_path.startsWith("data/"));
    const photos = uploaded.filter((f) => f.relative_path.startsWith("images/"));
    const removePhotos = async () => {
      const go = await confirm({ title: `Remove ${photos.length} ${photos.length === 1 ? "photo" : "photos"}?`, message: "They are deleted from your upload. You can add them again before you press Read my files.", confirmLabel: "Remove" });
      if (!go) return;
      for (const f of photos) {
        const r = await api(storeId, `/files/${f.id}`, { method: "DELETE" });
        if (!r.ok) { setError(r.message); break; }
      }
      await refresh();
    };
    const input = "mt-1 w-full rounded border border-border-subtle bg-white p-2";
    const later = req.ai_consented_at;
    // A later run with only photos has nothing to read: photos for existing products are added for free elsewhere.
    const addFiles = (files: File[]) => {
      const plan = planAIFiles(files);
      const onlyPhotos = plan.ok.length > 0 && plan.ok.every((f) => f.path.startsWith("images/"));
      if (later && onlyPhotos && !hasData) return setPhotosOnly(true);
      setPhotosOnly(false);
      void runUploads(plan);
    };
    return (
      <div className="space-y-8">
        <AIProgress current={0} />
        {later ? (
          <p className="text-sm text-foreground-secondary">We only add what is new. Products, pages and settings already in your store are kept as they are.</p>
        ) : (
          <p className="text-sm text-foreground-secondary">You can set up from a spreadsheet {MAX_AI_RUNS} times. Adding photos and editing are always free.</p>
        )}
        <section aria-labelledby="a1" className="space-y-4 rounded-lg border border-border-subtle p-5">
          <h2 id="a1" className="font-serif text-lg font-medium text-foreground">Your files</h2>
          <div
            onDragOver={(e) => { e.preventDefault(); setDragging(true); }}
            onDragLeave={() => setDragging(false)}
            onDrop={(e) => { e.preventDefault(); setDragging(false); if (editable && !busy) void filesFromDrop(e.dataTransfer).then(addFiles); }}
            className={`rounded-lg border-2 border-dashed p-6 text-center ${dragging ? "border-[color:var(--moss-700)] bg-[color:var(--moss-700)]/5" : "border-border-subtle"}`}
          >
            <p className="font-medium text-foreground">Drop your spreadsheet, photos and policy documents here</p>
            <p className="mt-1 text-sm text-foreground-secondary">
              Spreadsheets (.csv or .xlsx, up to 10 MB) from Shopify, WooCommerce, Etsy, Square or your own. Documents (.pdf, .docx, .txt, .md) help us write your pages. We read spreadsheets and documents with AI; photos are matched by name and not sent to AI. You can drop a whole folder.
            </p>
            <div className="mt-3 flex flex-wrap justify-center gap-2">
              <button type="button" disabled={!editable || busy} onClick={() => dataInput.current?.click()} className="rounded border border-border-subtle bg-white px-4 py-2 text-sm hover:bg-black/5 disabled:opacity-50">Choose files</button>
            </div>
            <input ref={dataInput} type="file" multiple accept=".csv,.xlsx,.pdf,.docx,.txt,.md,.jpg,.jpeg,.png,.webp,.gif" hidden onChange={(e) => { addFiles(Array.from(e.target.files ?? [])); e.target.value = ""; }} />
          </div>
          {photosOnly && (
            <p role="status" className="rounded bg-[color:var(--moss-700)]/5 p-3 text-sm text-foreground">
              No spreadsheet here, so there is nothing to read and no run is used.{" "}
              <Link href="/products/photos" className="text-[color:var(--moss-700)] underline">Add photos to your products</Link> instead; it is free.
            </p>
          )}
          <p className="text-sm text-foreground-secondary">
            No spreadsheet yet? <a href="/templates/assisted-onboarding/mark8ly-simple-sheet.xlsx" download className="text-[color:var(--moss-700)] underline">Download our simple sheet</a>, add one row per size or colour, then drop it here.
          </p>

          <UploadProgress jobs={jobs} onRetry={(paths) => void retry(paths)} onDismiss={() => setJobs([])} />
          {rejected.length > 0 && (
            <div aria-live="polite" className="space-y-1 text-sm">
              {rejected.map((r) => <p key={r.name} role="alert" className="text-[color:var(--danger)]">{r.name}: {r.reason}</p>)}
            </div>
          )}

          {uploaded.length > 0 && (
            <ul aria-label="Uploaded files" className="divide-y divide-border-subtle rounded-lg border border-border-subtle text-sm">
              {uploaded.filter((f) => /^(data|docs)\//.test(f.relative_path)).map((f) => (
                <li key={f.id} className="flex items-center justify-between gap-3 px-4 py-2">
                  <span className="truncate">{f.relative_path.replace(/^(data|docs)\//, "")} <span className="text-foreground-tertiary">· {formatBytes(f.size_bytes)} · read by AI</span></span>
                  <button type="button" onClick={() => void remove(f.id, f.relative_path)} className="text-[color:var(--danger)] underline" aria-label={`Remove ${f.relative_path}`}>Remove</button>
                </li>
              ))}
              {photos.length > 0 && (
                <li className="flex items-center justify-between gap-3 px-4 py-2">
                  <span>{photos.length} {photos.length === 1 ? "photo" : "photos"} <span className="text-foreground-tertiary">· matched to products by name, not sent to AI</span></span>
                  <button type="button" onClick={() => void removePhotos()} className="text-[color:var(--danger)] underline">Remove photos</button>
                </li>
              )}
            </ul>
          )}

          {later ? (
            <p className="text-sm text-foreground-secondary">You agreed on {consentDate(later)} that Mark8ly may read your files with AI. <button type="button" aria-expanded={aiDetails} onClick={() => setAiDetails((v) => !v)} className="text-[color:var(--moss-700)] underline">What is sent</button></p>
          ) : (
            <>
          <details className="text-sm">
            <summary className="cursor-pointer text-foreground-secondary">Tell us about your shop (optional): helps us write your pages</summary>
            <div className="mt-3 space-y-3">
              <label className="block">
                <span className="text-foreground-secondary">Your current website</span>
                <input value={about.site_url} maxLength={300} placeholder="https://" onChange={(e) => setAbout((a) => ({ ...a, site_url: e.target.value }))} className={input} />
              </label>
              <label className="block">
                <span className="text-foreground-secondary">Your returns rule, in your words</span>
                <textarea value={about.returns_rule} maxLength={MAX_NOTE_CHARS} rows={2} onChange={(e) => setAbout((a) => ({ ...a, returns_rule: e.target.value }))} className={input} />
              </label>
              <label className="block">
                <span className="text-foreground-secondary">What you sell, in a sentence or two</span>
                <textarea value={about.description} maxLength={MAX_NOTE_CHARS} rows={2} onChange={(e) => setAbout((a) => ({ ...a, description: e.target.value }))} className={input} />
              </label>
            </div>
          </details>

          <div className="space-y-2">
            <label className="flex items-start gap-2 text-sm">
              <input type="checkbox" checked={aiConsent} onChange={(e) => setAiConsent(e.target.checked)} className="mt-1" />
              <span>I&apos;m allowed to share these files, and Mark8ly may read my files with AI to set up my store.</span>
            </label>
            <button type="button" aria-expanded={aiDetails} onClick={() => setAiDetails((v) => !v)} className="text-sm text-[color:var(--moss-700)] underline">What is sent, and how long we keep it</button>
            {aiDetails && (
              <div className="space-y-3">
                <p className="text-sm text-foreground-secondary">{AI_CONSENT_TEXT}</p>
                <RetentionNotice />
              </div>
            )}
          </div>
            </>
          )}
          {later && aiDetails && <p className="text-sm text-foreground-secondary">{AI_CONSENT_TEXT}</p>}
          {error && <p role="alert" className="text-sm text-[color:var(--danger)]">{error}</p>}
          {req.ai_runs_left === 0 ? (
            <p className="text-sm text-foreground">This store has used its spreadsheet runs. Add products one by one in <Link href="/products/new" className="text-[color:var(--moss-700)] underline">Products</Link>, or ask our team instead below.</p>
          ) : req.ai_runs_left !== undefined && (
            <p className="text-xs text-foreground-secondary">Uses 1 of your {req.ai_runs_left === 1 ? "1 run" : `${req.ai_runs_left} runs`} left. A run counts once we have read your files.</p>
          )}
          <div className="flex flex-wrap items-center gap-3">
            <button type="button" disabled={!editable || !(aiConsent || later) || busy || submitting || !hasData || req.ai_runs_left === 0} onClick={() => void startAI()} className="rounded bg-[color:var(--moss-700)] px-5 py-2 text-sm font-medium text-white disabled:opacity-50">
              {submitting ? "Starting…" : "Read my files"}
            </button>
            <span className="text-xs text-foreground-tertiary">{hasData ? "A minute or a few, depending on size. We email you when it is ready." : "Add at least one spreadsheet first."}</span>
          </div>
        </section>

        <section className="space-y-3">
          <p className="text-sm text-foreground-secondary">
            Prefer a person?{" "}
            <button type="button" aria-expanded={preferPerson} onClick={() => setPreferPerson((v) => !v)} className="text-[color:var(--moss-700)] underline">Ask our team instead</button>
            . They use the files you upload here. You can ask once per store.
          </p>
          {preferPerson && (
            <div className="space-y-3">
              <label className="block text-sm">
                <span className="text-foreground-secondary">Anything we should know? (optional)</span>
                <textarea value={note} maxLength={MAX_NOTE_CHARS} onChange={(e) => setNote(e.target.value)} rows={3} className={input} />
              </label>
              <label className="flex items-start gap-2 text-sm">
                <input type="checkbox" checked={consent} onChange={(e) => setConsent(e.target.checked)} className="mt-1" />
                <span>{CONSENT_TEXT}</span>
              </label>
              <button type="button" disabled={!editable || !consent || busy || submitting || (uploaded.length === 0 && note.trim() === "")} onClick={() => void submit()} className="rounded border border-border-subtle px-4 py-2 text-sm hover:bg-black/5 disabled:opacity-50">
                {submitting ? "Sending…" : "Send to our team"}
              </button>
            </div>
          )}
        </section>
        {dialog}
      </div>
    );
  }

  return (
    <div className="space-y-8">
      <RetentionNotice />

      <section aria-labelledby="s1">
        <h2 id="s1" className="font-serif text-lg font-medium text-foreground">1. Download the workbook</h2>
        <p className="mt-1 text-sm text-foreground-secondary">Start with the Start here tab. Works in Google Sheets too.</p>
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
        <h2 id="s2" className="font-serif text-lg font-medium text-foreground">2. Upload your workbook</h2>
        <p className="mt-1 text-sm text-foreground-secondary">.xlsx or .csv, up to 10 MB each.</p>
        <input ref={dataInput} type="file" multiple accept=".csv,.xlsx" hidden onChange={(e) => { void runUploads(planDataFiles(Array.from(e.target.files ?? []))); e.target.value = ""; }} />
        <button type="button" disabled={!editable || busy} onClick={() => dataInput.current?.click()} className="mt-3 rounded border border-border-subtle px-4 py-2 text-sm hover:bg-black/5 disabled:opacity-50">Choose workbook</button>
      </section>

      <section aria-labelledby="s3">
        <h2 id="s3" className="font-serif text-lg font-medium text-foreground">3. Upload your photos folder</h2>
        <p className="mt-1 text-sm text-foreground-secondary">
          One folder: <code>products/&lt;handle&gt;/1.jpg</code>, <code>categories/&lt;handle&gt;.jpg</code>, <code>brand/logo.png</code>, <code>storefront/hero-1.jpg</code>. jpg, png, webp or gif, up to 15 MB each.
        </p>
        <input ref={imageInput} type="file" multiple hidden {...({ webkitdirectory: "" } as Record<string, string>)} onChange={(e) => { void runUploads(planImageFiles(Array.from(e.target.files ?? []))); e.target.value = ""; }} />
        <button type="button" disabled={!editable || busy} onClick={() => imageInput.current?.click()} className="mt-3 rounded border border-border-subtle px-4 py-2 text-sm hover:bg-black/5 disabled:opacity-50">Choose images folder</button>
      </section>

      <UploadProgress jobs={jobs} onRetry={(paths) => void retry(paths)} onDismiss={() => setJobs([])} />
      {rejected.length > 0 && (
        <section aria-live="polite" className="space-y-1 text-sm">
          {rejected.map((r) => (
            <p key={r.name} role="alert" className="text-[color:var(--danger)]">{r.name}: {r.reason}</p>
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
                <button type="button" onClick={() => void remove(f.id, f.relative_path)} className="text-[color:var(--danger)] underline" aria-label={`Remove ${f.relative_path}`}>Remove</button>
              </li>
            ))}
          </ul>
        </section>
      )}

      <section aria-labelledby="s5" className="space-y-3">
        <h2 id="s5" className="font-serif text-lg font-medium text-foreground">4. Send to our team</h2>
        <label className="block text-sm">
          <span className="text-foreground-secondary">Anything we should know? (optional)</span>
          <textarea value={note} maxLength={MAX_NOTE_CHARS} onChange={(e) => setNote(e.target.value)} rows={3} className="mt-1 w-full rounded border border-border-subtle p-2" />
        </label>
        <label className="flex items-start gap-2 text-sm">
          <input type="checkbox" checked={consent} onChange={(e) => setConsent(e.target.checked)} className="mt-1" />
          <span>{CONSENT_TEXT}</span>
        </label>
        <p className="text-xs text-foreground-tertiary">One request per store. Files cannot be changed after sending.</p>
        {error && <p role="alert" className="text-sm text-[color:var(--danger)]">{error}</p>}
        <button type="button" disabled={!editable || !consent || busy || submitting || (uploaded.length === 0 && note.trim() === "")} onClick={() => void submit()} className="rounded bg-[color:var(--moss-700)] px-5 py-2 text-sm font-medium text-white disabled:opacity-50">
          {submitting ? "Sending…" : "Send request"}
        </button>
      </section>
      {dialog}
    </div>
  );
}
