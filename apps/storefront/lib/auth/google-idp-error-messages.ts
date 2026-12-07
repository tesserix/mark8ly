// Maps the error codes a Google sign-in can send the shopper back to
// /sign-in?error=<code> with (app/auth/google/finish/route.ts, and the admin
// app's /auth/google/callback for a shopper attempt) to a truthful,
// shopper-facing message.
//
// `code` here is always one of a small, fixed set of strings those routes
// put in the URL (never raw provider text), so looking it up here never
// risks rendering an internal error string to the shopper.
const MESSAGES: Record<string, string> = {
  email_not_verified:
    "Google hasn't verified this account's email address yet. Verify it with Google, then try Continue with Google again.",
  store_not_found: "Could not resolve this store. Please try again.",
  invalid_host: "Could not validate the host for sign-in. Please try again.",
  invalid_request: "Something went wrong with that Google sign-in link. Please try again.",
  invalid_code: "That sign-in link expired. Try again.",
  invalid_state: "That sign-in link expired. Try again.",
  google_failed: "Google sign-in didn't complete. Try again.",
  unavailable: "Sign-in is unavailable right now. Try again shortly.",
  internal_error: "Sign-in is unavailable right now. Try again shortly.",
};

const DEFAULT_MESSAGE =
  "Something went wrong signing in with Google. Please try again.";

/**
 * googleIdpErrorMessage returns the truthful, distinct message for a
 * known Google sign-in error code, or a generic (but still honest)
 * fallback for anything else. Returns null for no code at all, so
 * callers can tell "no error to show" from "show the generic message".
 */
export function googleIdpErrorMessage(code: string | undefined | null): string | null {
  if (!code) return null;
  return MESSAGES[code] ?? DEFAULT_MESSAGE;
}
