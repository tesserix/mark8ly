/**
 * Normalises every shape marketplace-api returns on a login path into one union.
 *
 * Shapes:
 *   - /auth/login, /auth/google/callback, /auth/mfa-challenge success ->
 *       { data: { uid, email, tenant_id, mfa_required?, email_otp_required? } }
 *   - /auth/otp/verify success -> { uid, tenant_id }   (top level, no data)
 *   - any error                -> { error, message }   (flat)
 *
 * Two DIFFERENT second factors are represented here: the authenticator-app
 * gate (`mfa_required`) and the new-device emailed code
 * (`email_otp_required`). Handling one and not the other is exactly the
 * defect that took merchant login down in #493/#502 — the server said
 * email_otp_required, the client read only mfa_required, and the
 * code-entry screen never rendered.
 */
export type LoginOutcome =
  | { kind: "complete"; uid?: string; email?: string; tenantId?: string }
  | { kind: "mfa_required" }
  | { kind: "email_otp_required" };

export class LoginResponseError extends Error {}

/** True when `key` is exactly `true` at EITHER nesting level.
 *
 * The envelopes are inconsistent by endpoint — some nest under `data`,
 * /auth/otp/verify does not. Checking only the level we expect is what makes
 * a nesting change silently complete a login with a factor outstanding,
 * which is the defect class this module exists to stop. We act only on
 * `=== true`, so an unexpected placement can at worst prompt for a factor
 * that was not needed — never skip one. */
function flagAtEitherLevel(top: Record<string, unknown>, data: Record<string, unknown>, key: string): boolean {
  return top[key] === true || data[key] === true;
}

export function parseLoginResponse(body: unknown): LoginOutcome {
  if (typeof body !== "object" || body === null) {
    throw new LoginResponseError("login response was not an object");
  }
  const top = body as Record<string, unknown>;
  const data = (typeof top.data === "object" && top.data !== null
    ? (top.data as Record<string, unknown>)
    : {}) as Record<string, unknown>;

  // Step-ups first: a body carrying both a factor requirement and a completion
  // must never be read as complete.
  if (flagAtEitherLevel(top, data, "mfa_required")) return { kind: "mfa_required" };
  if (flagAtEitherLevel(top, data, "email_otp_required")) return { kind: "email_otp_required" };
  // A factor this app has no screen for (the old Zitadel TOTP / hosted-UI
  // handoff shapes) must fail closed, never read as a completed login.
  if (flagAtEitherLevel(top, data, "totp_required") || top.handoff_url || data.handoff_url) {
    throw new LoginResponseError("login response asked for a step-up this app cannot complete");
  }

  const uid = typeof data.uid === "string" ? data.uid : typeof top.uid === "string" ? top.uid : "";
  const tenantId =
    typeof data.tenant_id === "string" ? data.tenant_id
    : typeof top.tenant_id === "string" ? top.tenant_id : "";
  const email = typeof data.email === "string" ? data.email : "";

  // A body with NEITHER a step-up NOR an identity carries no information
  // this function understands, and must throw rather than be read as done.
  if (!uid && !tenantId) {
    throw new LoginResponseError("login response carried neither a step-up nor an identity");
  }
  return {
    kind: "complete",
    ...(uid ? { uid } : {}),
    ...(email ? { email } : {}),
    ...(tenantId ? { tenantId } : {}),
  };
}

// marketplace-api answers a refused sign-in with a bare code and no message.
const LOGIN_ERROR_COPY: Record<string, string> = {
  invalid_credentials: "Incorrect email or password.",
  invalid_totp: "That code didn't work. Check it and try again.",
  not_confirmed:
    "Your email address isn't confirmed yet. Check your inbox for the confirmation email, then sign in.",
  reset_required:
    "You need to reset your password before you can sign in. Use “Forgot password?” to choose a new one.",
  too_many_attempts: "Too many sign-in attempts. Wait a few minutes, then try again.",
  // marketplace-api's /auth/login: the password was right but the account has no store.
  forbidden: "We couldn't find a store for this account. Did you finish onboarding?",
  // The passkey sign-in's answer for a disabled seller.
  account_disabled: "This account is disabled. Contact support.",
};

/** The user-facing message for a sign-in error code, or undefined when the code has none. */
export function loginErrorMessage(code: string): string | undefined {
  return LOGIN_ERROR_COPY[code];
}
