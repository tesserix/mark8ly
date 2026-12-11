import { ZitadelAuthError } from "./zitadel-client";

/**
 * Forgot-password on the Cognito seller pool, through marketplace-api
 * (internal/auth/mobileauth). Sellers migrated from the old sign-in are
 * emailed a reset code, so this is also how they first sign in on AWS.
 */
export const FORGOT_PATH = "/api/v1/mobile/admin/auth/password/forgot";
export const RESET_PATH = "/api/v1/mobile/admin/auth/password/reset";

/** The seller pool's rule, shown before the merchant types, not after. */
export const PASSWORD_RULE =
  "At least 12 characters, with an upper and lower case letter, a number and a symbol.";

export function meetsPasswordRule(pw: string): boolean {
  return (
    pw.length >= 12 && /[a-z]/.test(pw) && /[A-Z]/.test(pw) && /[0-9]/.test(pw) && /[^A-Za-z0-9]/.test(pw)
  );
}

async function post(baseUrl: string, path: string, body: unknown, fetchImpl: typeof fetch): Promise<void> {
  let res: Response;
  try {
    res = await fetchImpl(baseUrl + path, {
      method: "POST",
      headers: { "Content-Type": "application/json", Accept: "application/json" },
      body: JSON.stringify(body),
    });
  } catch {
    throw new ZitadelAuthError("network", "No connection. Check your network and try again.");
  }
  if (res.ok) return;
  let parsed: { error?: string; message?: string } = {};
  try {
    parsed = (await res.json()) as typeof parsed;
  } catch {
    parsed = {};
  }
  throw new ZitadelAuthError(parsed.error ?? `http_${res.status}`, parsed.message ?? "");
}

export function createPasswordReset(baseUrl: string, fetchImpl: typeof fetch = fetch) {
  return {
    /** Emails a code. Succeeds whether or not the address has an account. */
    requestCode: (email: string) => post(baseUrl, FORGOT_PATH, { email: email.trim() }, fetchImpl),
    /** Sets the new password with the emailed code. */
    reset: (email: string, code: string, password: string) =>
      post(baseUrl, RESET_PATH, { email: email.trim(), code: code.trim(), password }, fetchImpl),
  };
}
