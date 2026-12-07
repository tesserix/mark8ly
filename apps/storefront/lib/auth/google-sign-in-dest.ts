// The small, fixed set of post-sign-in destinations the storefront's
// Google flow is allowed to land on. The destination round-trips through
// URLs the browser follows, so it must be constrained to a fixed allowlist
// rather than trusted as an arbitrary path.
export const GOOGLE_SIGNIN_DESTS = ["/account", "/account/security"] as const;

export type GoogleSignInDest = (typeof GOOGLE_SIGNIN_DESTS)[number];

export function isGoogleSignInDest(value: unknown): value is GoogleSignInDest {
  return (
    typeof value === "string" &&
    (GOOGLE_SIGNIN_DESTS as readonly string[]).includes(value)
  );
}
