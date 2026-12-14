// Per-device memory for the "add a passkey" offer, kept in localStorage.
// It is a convenience only: a missing, corrupt or unavailable store reads as
// the defaults and a failed write is dropped.

export type OfferState = { dismissals: number; lastDismissedAt: string | null; done: boolean };

const KEY = "m8.passkeyOffer.v1";

export function readOfferState(): OfferState {
  try {
    const v = JSON.parse(localStorage.getItem(KEY) ?? "null") as Partial<Record<keyof OfferState, unknown>> | null;
    return {
      dismissals: typeof v?.dismissals === "number" ? v.dismissals : 0,
      lastDismissedAt: typeof v?.lastDismissedAt === "string" ? v.lastDismissedAt : null,
      done: v?.done === true,
    };
  } catch {
    return { dismissals: 0, lastDismissedAt: null, done: false };
  }
}

/** Records that this device signs in with a passkey, so the offer stops. */
export function markPasskeyDone(): void {
  try {
    localStorage.setItem(KEY, JSON.stringify({ ...readOfferState(), done: true }));
  } catch {
    // Storage unavailable (private mode, blocked): the offer may show again.
  }
}

const RETRY_AFTER_MS = 30 * 86_400_000;

/** Offer until a passkey is set up: again 30 days after one "Not now", never after two. */
export function shouldOfferPasskey(state: OfferState, now: Date): boolean {
  if (state.done || state.dismissals >= 2) return false;
  if (state.dismissals === 0 || !state.lastDismissedAt) return true;
  return now.getTime() - Date.parse(state.lastDismissedAt) >= RETRY_AFTER_MS;
}

export function recordDismissal(now: Date): void {
  try {
    const s = readOfferState();
    localStorage.setItem(KEY, JSON.stringify({ ...s, dismissals: s.dismissals + 1, lastDismissedAt: now.toISOString() }));
  } catch {
    // Storage unavailable: the offer may show again.
  }
}

/**
 * The httpOnly cookie a fresh non-passkey sign-in sets so the admin layout
 * shows the offer once. It carries the session cookie's domain: sign-in and
 * the Google callback run on the canonical admin host, then redirect to the
 * store's admin host, whose layout must see it. Server-side only.
 */
export const PASSKEY_OFFER_COOKIE = "m8_offer_passkey";

export function passkeyOfferCookie(maxAge: number) {
  return {
    name: PASSKEY_OFFER_COOKIE,
    value: maxAge ? "1" : "",
    httpOnly: true,
    secure: true,
    sameSite: "lax" as const,
    path: "/",
    domain: process.env.SESSION_COOKIE_DOMAIN || undefined,
    maxAge,
  };
}
