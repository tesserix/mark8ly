"use client";

import { formatBytes } from "@/lib/assistedOnboarding";

export type UploadJob = {
  path: string;
  size: number;
  loaded: number;
  state: "queued" | "uploading" | "retrying" | "finalizing" | "done" | "failed";
  attempt?: number;
  error?: string;
};

const pct = (loaded: number, size: number) => (size > 0 ? Math.min(100, Math.round((loaded / size) * 100)) : 100);

function Bar({ value, tone }: { value: number; tone: "active" | "done" | "failed" }) {
  const colour = tone === "failed" ? "bg-[color:var(--danger)]" : tone === "done" ? "bg-[color:var(--moss-700)]" : "bg-[color:var(--moss-700)]";
  return (
    <div className="h-1.5 w-full overflow-hidden rounded-full bg-black/10" role="progressbar" aria-valuemin={0} aria-valuemax={100} aria-valuenow={value}>
      <div className={`h-full rounded-full transition-[width] duration-200 ${colour}`} style={{ width: `${value}%` }} />
    </div>
  );
}

function StateLabel({ job }: { job: UploadJob }) {
  if (job.state === "done") return <span className="text-[color:var(--moss-700)]">✓ Uploaded</span>;
  if (job.state === "failed") return <span className="text-[color:var(--danger)]">Failed</span>;
  if (job.state === "finalizing") return <span className="text-foreground-secondary">Finishing…</span>;
  if (job.state === "retrying") return <span className="text-[color:var(--warning)]">Retrying (attempt {job.attempt})…</span>;
  if (job.state === "queued") return <span className="text-foreground-tertiary">Waiting</span>;
  return <span className="text-foreground-secondary">{pct(job.loaded, job.size)}%</span>;
}

/** Overall and per-file upload progress with a success summary and retry for failures. */
export function UploadProgress({ jobs, onRetry, onDismiss }: { jobs: UploadJob[]; onRetry?: (paths: string[]) => void; onDismiss?: () => void }) {
  if (jobs.length === 0) return null;
  const total = jobs.reduce((n, j) => n + j.size, 0);
  const loaded = jobs.reduce((n, j) => n + (j.state === "done" ? j.size : Math.min(j.loaded, j.size)), 0);
  const done = jobs.filter((j) => j.state === "done").length;
  const failed = jobs.filter((j) => j.state === "failed");
  const running = jobs.some((j) => j.state === "queued" || j.state === "uploading" || j.state === "retrying" || j.state === "finalizing");
  const allDone = !running && failed.length === 0;
  const overall = pct(loaded, total);

  const heading = running
    ? `Uploading ${done} of ${jobs.length} files`
    : allDone
      ? `${jobs.length} ${jobs.length === 1 ? "file" : "files"} uploaded successfully`
      : `${done} uploaded, ${failed.length} failed`;

  return (
    <section aria-live="polite" className="rounded-lg border border-border-subtle bg-white p-4 shadow-sm">
      <div className="flex items-center justify-between gap-3">
        <h3 className="text-sm font-medium text-foreground">
          {allDone && <span className="mr-1.5 text-[color:var(--moss-700)]">✓</span>}
          {heading}
        </h3>
        <span className="text-xs text-foreground-tertiary">{formatBytes(loaded)} of {formatBytes(total)}</span>
      </div>
      <div className="mt-2"><Bar value={overall} tone={allDone ? "done" : failed.length > 0 && !running ? "failed" : "active"} /></div>

      <ul className="mt-3 max-h-56 space-y-2 overflow-auto pr-1">
        {jobs.map((j) => (
          <li key={j.path} className="text-xs">
            <div className="flex items-center justify-between gap-3">
              <span className="truncate text-foreground" title={j.path}>{j.path}</span>
              <span className="shrink-0"><StateLabel job={j} /></span>
            </div>
            {j.state !== "queued" && (
              <div className="mt-1"><Bar value={j.state === "done" ? 100 : pct(j.loaded, j.size)} tone={j.state === "failed" ? "failed" : j.state === "done" ? "done" : "active"} /></div>
            )}
            {j.state === "failed" && j.error && <p role="alert" className="mt-1 text-[color:var(--danger)]">{j.error}</p>}
          </li>
        ))}
      </ul>

      {!running && (
        <div className="mt-3 flex items-center gap-3">
          {failed.length > 0 && onRetry && (
            <button type="button" onClick={() => onRetry(failed.map((j) => j.path))} className="rounded border border-border-subtle px-3 py-1.5 text-xs hover:bg-black/5">
              Retry {failed.length} failed
            </button>
          )}
          {onDismiss && <button type="button" onClick={onDismiss} className="text-xs text-foreground-secondary underline">Dismiss</button>}
        </div>
      )}
    </section>
  );
}
