import { consumeSharedWindow } from "@repo/aws-runtime";

// The shared store enforces a per-visitor sliding window across server instances.
export const PROMO_WINDOW_MS = 10 * 60 * 1000;
export const PROMO_MAX_ATTEMPTS = 12;

const attempts = new Map<string, number[]>();

/**
 * Records an attempt for `key` and reports whether it is within the cap.
 *
 * `now` is a parameter so the window can be tested without sleeping.
 */
export async function allowPromoCheck(
  key: string,
  now: number = Date.now(),
): Promise<boolean> {
  const shared = await consumeSharedWindow(
    key,
    PROMO_WINDOW_MS,
    PROMO_MAX_ATTEMPTS,
  );
  if (shared !== null) return shared;
  const cutoff = now - PROMO_WINDOW_MS;
  const fresh = (attempts.get(key) ?? []).filter((t) => t > cutoff);

  if (fresh.length >= PROMO_MAX_ATTEMPTS) {
    // Write the pruned list back even on refusal, so a key that stops being
    // used stops holding its timestamps.
    attempts.set(key, fresh);
    return false;
  }
  if (!attempts.has(key) && attempts.size >= 10000) {
    for (const [identity, times] of attempts)
      if (!times.some((t) => t > cutoff)) attempts.delete(identity);
    if (attempts.size >= 10000) return false;
  }
  fresh.push(now);
  attempts.set(key, fresh);
  return true;
}

/** Clears all buckets. Tests only — nothing in the app calls it. */
export function resetPromoRateLimit(): void {
  attempts.clear();
}
