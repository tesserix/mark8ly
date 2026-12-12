// Pure helpers behind the admin app's "Continue with Google" flow
// (marketplace-api /auth/google/*), kept out of the route and the form so
// they stay covered by apps/admin's vitest config.

// Codes the Cognito-stack Google callback (app/auth/google/callback/route.ts)
// sends back to /login. marketplace-api's codes, plus google_failed for
// Google's own `error` param. Anything else (unavailable, internal_error,
// an unknown code) gets the generic line.
const COGNITO_GOOGLE_ERROR_COPY: Record<string, string> = {
  google_identity_mismatch:
    "Choose the Google account with the same email as your signed-in account. Nothing was changed.",
  google_link_incomplete:
    "Google is linked and password access is disabled, but credential cleanup is incomplete. Return to Security and finish switching to Google.",
  reauthentication_required:
    "Sign in again before changing your sign-in method.",
  no_session: "Sign in before changing your sign-in method.",
  no_account:
    "There's no mark8ly seller account for this Google email. Sign up to create your store.",
  account_disabled: "This account is disabled. Contact support.",
  email_not_verified: "Your Google account's email isn't verified.",
  invalid_state: "That sign-in link expired. Try again.",
  google_failed: "Google sign-in didn't complete. Try again.",
  not_member:
    "We couldn't find a store for this account. Did you finish onboarding?",
};

export function messageForCognitoGoogleError(code: string): string {
  return (
    COGNITO_GOOGLE_ERROR_COPY[code] ??
    "Sign-in is unavailable right now. Try again shortly."
  );
}

/**
 * The binding cookie ties a Google sign-in's sealed state to the browser
 * that started it (login CSRF). Set by the start action, read and cleared
 * by the callback. On the session cookie's domain so the storefront's
 * shopper start and this app's callback see the same cookie.
 */
export const GOOGLE_BIND_COOKIE = "m8_google_bind";

export function googleBindCookie(value: string, maxAge: number) {
  return {
    name: GOOGLE_BIND_COOKIE,
    value,
    httpOnly: true,
    secure: true,
    sameSite: "lax" as const,
    path: "/",
    domain: process.env.SESSION_COOKIE_DOMAIN || undefined,
    maxAge,
  };
}
