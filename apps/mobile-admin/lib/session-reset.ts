/**
 * Whether the signed-in identity has changed, so cached queries and the
 * remembered store must be dropped before the next account sees them.
 *
 * Under Zitadel `user` is always null, so the uid never changes there:
 * signing out (or a lapsed session) is the identity change instead. Without
 * it the last store stayed in memory and the next account asked for it.
 */
export function identityChanged(
  prev: { uid: string | null; signedIn: boolean | null },
  next: { uid: string | null; signedIn: boolean },
): boolean {
  const uidChanged = prev.uid !== null && prev.uid !== next.uid;
  const signedOut = prev.signedIn === true && !next.signedIn;
  return uidChanged || signedOut;
}
