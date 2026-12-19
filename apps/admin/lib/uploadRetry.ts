export const MAX_ATTEMPTS = 5;
const BASE_MS = 1000;
const CAP_MS = 30_000;

/** An upload step failure that says whether another attempt can help and how long to wait. */
export class UploadError extends Error {
  constructor(message: string, readonly status: number, readonly retryAfterMs = 0) {
    super(message);
  }
  get retryable() {
    return this.status === 0 || this.status === 408 || this.status === 429 || this.status >= 500;
  }
}

/** Exponential backoff with jitter, never shorter than the server's Retry-After. */
export function backoffMs(attempt: number, retryAfterMs = 0, rand: () => number = Math.random): number {
  const exp = Math.min(CAP_MS, BASE_MS * 2 ** (attempt - 1));
  return Math.max(retryAfterMs, Math.round(exp * (0.5 + rand() / 2)));
}

/** Parses a Retry-After header in seconds; 0 when absent or not numeric. */
export function parseRetryAfter(h: string | null): number {
  const n = Number(h);
  return Number.isFinite(n) && n > 0 ? Math.min(n * 1000, 120_000) : 0;
}

/** Runs `step` until it succeeds, a non-retryable error occurs, or attempts run out. */
export async function withRetry<T>(
  step: (attempt: number) => Promise<T>,
  opts: { onRetry?: (attempt: number, err: UploadError, waitMs: number) => void; sleep?: (ms: number) => Promise<void>; rand?: () => number } = {},
): Promise<T> {
  const sleep = opts.sleep ?? ((ms) => new Promise<void>((r) => setTimeout(r, ms)));
  for (let attempt = 1; ; attempt++) {
    try {
      return await step(attempt);
    } catch (e) {
      const err = e instanceof UploadError ? e : new UploadError(e instanceof Error ? e.message : "Upload failed", 0);
      if (!err.retryable || attempt >= MAX_ATTEMPTS) throw err;
      const wait = backoffMs(attempt, err.retryAfterMs, opts.rand);
      opts.onRetry?.(attempt + 1, err, wait);
      await sleep(wait);
    }
  }
}
