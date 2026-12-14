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
