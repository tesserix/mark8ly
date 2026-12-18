import * as SecureStore from 'expo-secure-store';
import { create } from 'zustand';

// Per-device memory for the "add a passkey" offer: the web card's rules
// (apps/admin/lib/auth/passkey-offer.ts), kept in SecureStore. A convenience
// only: a missing, corrupt or unreadable value reads as the defaults and a
// failed write is dropped.

export type OfferState = { dismissals: number; lastDismissedAt: string | null; done: boolean };

const KEY = 'mark8ly_passkey_offer_v1';
const RETRY_AFTER_MS = 30 * 86_400_000;

export async function readOfferState(): Promise<OfferState> {
  try {
    const v = JSON.parse((await SecureStore.getItemAsync(KEY)) ?? 'null') as Partial<
      Record<keyof OfferState, unknown>
    > | null;
    return {
      dismissals: typeof v?.dismissals === 'number' ? v.dismissals : 0,
      lastDismissedAt: typeof v?.lastDismissedAt === 'string' ? v.lastDismissedAt : null,
      done: v?.done === true,
    };
  } catch {
    return { dismissals: 0, lastDismissedAt: null, done: false };
  }
}

async function write(next: (s: OfferState) => OfferState): Promise<void> {
  try {
    await SecureStore.setItemAsync(KEY, JSON.stringify(next(await readOfferState())));
  } catch {
    // Storage unavailable: the offer may show again.
  }
}

/** Offer until a passkey is set up: again 30 days after one "Not now", never after two. */
export function shouldOfferPasskey(state: OfferState, now: Date): boolean {
  if (state.done || state.dismissals >= 2) return false;
  if (state.dismissals === 0 || !state.lastDismissedAt) return true;
  return now.getTime() - Date.parse(state.lastDismissedAt) >= RETRY_AFTER_MS;
}

export function recordDismissal(now: Date): Promise<void> {
  return write((s) => ({ ...s, dismissals: s.dismissals + 1, lastDismissedAt: now.toISOString() }));
}

/** Records that this device signs in with a passkey, so the offer stops. */
export function markPasskeyDone(): Promise<void> {
  return write((s) => ({ ...s, done: true }));
}

/**
 * Set by a completed non-passkey sign-in, taken by PasskeyOfferSheet once the
 * app is showing. In memory on purpose: the offer follows a sign-in, not a launch.
 */
export const usePasskeyOfferArmed = create<{ armed: boolean; requested: boolean }>(() => ({
  armed: false,
  requested: false,
}));

export function armPasskeyOffer(): void {
  usePasskeyOfferArmed.setState({ armed: true });
}

/** Opens the set-up sheet on the seller's request, whatever the offer's history. */
export function openPasskeySetup(): void {
  usePasskeyOfferArmed.setState({ armed: true, requested: true });
}
