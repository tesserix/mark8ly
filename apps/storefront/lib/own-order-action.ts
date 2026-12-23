// The shopper's own cancel or return already shows a confirmation; for a short
// while afterwards the order page shouldn't announce the events it caused
// ("Order cancelled", "Refund issued") a second time.
const WINDOW_MS = 30_000;
let lastOwnAction = 0;

export function markOwnOrderAction(now: number = Date.now()): void {
  lastOwnAction = now;
}

export function isOwnOrderActionRecent(now: number = Date.now()): boolean {
  return now - lastOwnAction < WINDOW_MS;
}
