// Server-side client for marketplace-api's storefront customer auth
// endpoints (POST /auth/customer/{login,register,verify-email,forgot,reset}
// and the shopper half of /auth/google/*), on the Cognito shoppers pool.
//
// SERVER-SIDE ONLY: the endpoints sit behind the X-Internal-Auth secret, so
// this module must only be imported from a server action or route handler,
// never from client components.
//
//   POST /auth/customer/login  <- {login_name, password}
//   200 complete   -> {"data": {"uid": string, "email": string}}
//   401 rejected   -> {"error": "invalid_credentials"}
//   401 unverified -> {"error": "not_confirmed"} (login only — see below)
//   5xx            -> {"error": "<code>"}
//
// The 401 case is deliberately collapsed to ONE outcome: a different answer
// for "wrong password" and "no such account" would be an
// account-enumeration oracle on a public storefront. This client must not
// reintroduce that distinction: every 401 maps to the same `rejected`
// outcome below, with no further detail. A 5xx or a transport failure is a
// DIFFERENT, distinguishable case (AuthBffCustomerError, thrown rather than
// returned) so the UI can tell "wrong credentials" from "auth is down".
//
// One 401 code is the deliberate exception: not_confirmed (or the older
// email_not_verified) is surfaced as its own `email_not_verified` outcome,
// not collapsed. See parseCustomerOutcome's handling of it below for why
// this does not reopen the enumeration oracle.

function customerAuthBaseURL(): string {
  return process.env.MARKETPLACE_API_URL ?? "http://localhost:8088";
}

/**
 * The shared service-to-service secret the customer endpoints require in
 * the X-Internal-Auth header — the same scheme and the same env var this
 * app already uses for marketplace-api's internal routes (see
 * app/api/internal/orders/[id]/invoice/route.ts).
 *
 * /auth/customer/login answers whether a {login_name, password} pair is
 * valid, so without this header it is a credential oracle over every
 * shopper. Read from server config, never a NEXT_PUBLIC_* variable, which
 * would ship the secret to the browser bundle.
 *
 * Read at call time rather than module scope so a value injected after
 * module evaluation (and a test's stubbed env) is still seen.
 */
function internalAuthHeader(): Record<string, string> {
  const secret = process.env.MARKETPLACE_INTERNAL_AUTH_SECRET ?? "";
  return secret ? { "X-Internal-Auth": secret } : {};
}

/**
 * Outcome of POST /auth/customer/login. The endpoint mints no session; the
 * caller, apps/storefront/app/sign-in/actions.ts, does that itself.
 */
export type CustomerAuthOutcome =
  | { kind: "complete"; uid: string; email: string }
  | { kind: "rejected" }
  | { kind: "email_not_verified" };

/**
 * Thrown for anything that is NOT one of the endpoint's normal outcomes:
 * a 5xx, a malformed 2xx body, or a transport-level failure
 * (fetch rejecting outright). Deliberately distinct from the `rejected`
 * union member above so callers can tell "the credential was wrong" from
 * "we couldn't find out" and avoid, e.g., telling a customer their
 * password is wrong when auth is actually down.
 *
 * `message` is always a fixed, static string — never built from the
 * request body or the raw response body — so a password can never end up
 * in a thrown error.
 */
export class AuthBffCustomerError extends Error {
  constructor(
    public status: number,
    public code: string,
  ) {
    super(`auth-bff customer endpoint error: ${code} (status ${status})`);
    this.name = "AuthBffCustomerError";
  }
}

interface VerifyCustomerCredentialArgs {
  loginName: string;
  password: string;
}

/** Narrow, structurally-typed shapes for the bodies we read fields off of.
 *  Never logged or embedded in an error — see AuthBffCustomerError above. */
type CustomerLoginBody = {
  data?: { uid?: unknown; email: string };
  totp_required?: unknown;
  handoff_url?: unknown;
};

/**
 * verifyCustomerCredential submits {login_name, password} to
 * POST /auth/customer/login and returns the resulting outcome.
 *
 * Never call this from a client component or route that ships to the
 * browser — see the file header.
 */
export async function verifyCustomerCredential(
  args: VerifyCustomerCredentialArgs,
): Promise<CustomerAuthOutcome> {
  const res = await postToCustomerEndpoint("/auth/customer/login", {
    login_name: args.loginName,
    password: args.password,
  });
  return parseCustomerOutcome(res);
}

/** Shared POST + transport-failure handling for every endpoint. */
async function postToCustomerEndpoint(
  path: string,
  body: Record<string, string>,
): Promise<Response> {
  try {
    return await fetch(`${customerAuthBaseURL()}${path}`, {
      method: "POST",
      headers: { "Content-Type": "application/json", ...internalAuthHeader() },
      body: JSON.stringify(body),
      cache: "no-store",
    });
  } catch {
    // A network-level failure (fetch rejects). Deliberately no cause/detail
    // from the caught error is included — it could theoretically echo
    // request internals — and the request body (which may hold the
    // password) is never referenced here.
    throw new AuthBffCustomerError(0, "network_error");
  }
}

/** Login response parsing: 401 -> the single `rejected` outcome (with
 *  one explicit exception, see below), other non-2xx ->
 *  AuthBffCustomerError, 2xx -> the completed outcome. */
async function parseCustomerOutcome(
  res: Response,
): Promise<CustomerAuthOutcome> {
  if (res.status === 401) {
    // A wrong password and an unknown account arrive here as the identical
    // {"error": "invalid_credentials"} body. Collapse those to one outcome
    // with no further detail — do not read the `error` field for anything
    // but the one allowlisted exception below.
    //
    // The ONE exception: {"error": "not_confirmed"}. This is safe to
    // surface distinctly, unlike every other 401, because marketplace-api
    // only returns it AFTER Cognito has checked the password, i.e. the
    // caller already holds this account's correct password. Revealing
    // "email_not_verified" instead of the generic rejection tells such a
    // caller nothing they didn't already prove they knew — it is not a new
    // account-enumeration oracle for someone who does NOT hold a valid
    // credential, because they can never reach this branch in the first
    // place (they get collapsed `rejected`, like everyone else without the
    // password). Do not "helpfully" fold this back into `rejected` — that
    // would silently reintroduce the storefront bug where a customer with
    // the CORRECT password is told their password is wrong, with no path
    // to recovery (see the phase brief / customer-signup-messages.ts's
    // already-written, previously-unreachable copy for this exact case).
    //
    // Read the body defensively: anything other than exactly one of those
    // two codes — an unknown code, a missing field, a
    // malformed body — falls through to the collapsed `rejected` outcome
    // below. This must stay an explicit allowlist of literal strings,
    // never a passthrough of whatever the body says.
    try {
      const body = (await res.json()) as { error?: string };
      // email_not_verified is the older name for the same state.
      if (body.error === "email_not_verified" || body.error === "not_confirmed") {
        return { kind: "email_not_verified" };
      }
    } catch {
      // Non-JSON or unreadable body — fall through to `rejected`.
    }
    return { kind: "rejected" };
  }

  if (!res.ok) {
    let code = `http_${res.status}`;
    try {
      const errBody = (await res.json()) as { error?: string };
      if (typeof errBody.error === "string" && errBody.error) {
        code = errBody.error;
      }
    } catch {
      // Non-JSON error body — keep the http_<status> fallback code.
    }
    throw new AuthBffCustomerError(res.status, code);
  }

  let body: CustomerLoginBody;
  try {
    body = (await res.json()) as CustomerLoginBody;
  } catch {
    throw new AuthBffCustomerError(res.status, "invalid_response_body");
  }

  // Only an identity completes a sign-in. A step-up this storefront has no
  // screen for (the old Zitadel TOTP / hosted-UI handoff) fails closed,
  // even alongside an identity.
  if (body?.totp_required || body?.handoff_url) {
    throw new AuthBffCustomerError(res.status, "unrecognised_response_shape");
  }
  if (body?.data && typeof body.data.uid === "string") {
    return { kind: "complete", uid: body.data.uid, email: body.data.email };
  }

  throw new AuthBffCustomerError(res.status, "unrecognised_response_shape");
}

// ---------------------------------------------------------------------------
// Customer sign-up: POST /auth/customer/register and
// POST /auth/customer/verify-email.
//
// Outcomes are NOT collapsed to one value the way the 401 password path
// is. There is no account-enumeration concern here — a sign-up caller
// chooses the email being registered, so a distinct code tells them
// nothing they did not already control — and each of register's failure
// codes (email_taken, weak_password, ...) needs its own truthful, distinct
// copy. See
// lib/auth/customer-signup-messages.ts and the phase brief's constraint
// that email_taken (a permanent state for that address) must never read
// like verification_email_failed (the account was rolled back, so
// retrying genuinely works).
//
// A genuinely unreadable failure (malformed body, transport error) still
// throws AuthBffCustomerError, exactly like every other client in this
// file, so a caller can tell "the server told us no" from "we couldn't
// find out".

interface RegisterCustomerAccountArgs {
  email: string;
  password: string;
  givenName?: string;
  familyName?: string;
  /** Names the store in the verification email (Cognito CustomMessage). */
  storeName?: string;
}

/** Outcome of POST /auth/customer/register. */
export type CustomerRegisterOutcome =
  | { kind: "created"; uid: string; email: string }
  /**
   * `code` is one of marketplace-api's register outcomes (email_taken,
   * weak_password, invalid_request, ...) or an `http_<status>`/
   * `*_response_*` fallback for anything unrecognised. Never rendered to
   * the shopper verbatim — see customer-signup-messages.ts.
   */
  | { kind: "failed"; code: string };

/** Wire shape for POST /auth/customer/register's 2xx body. */
type CustomerRegisterBody = { data: { uid: string; email: string } };

/**
 * registerCustomerAccount submits {email, password[, given_name,
 * family_name]} to POST /auth/customer/register and returns the resulting
 * outcome. The account it creates is UNVERIFIED until a follow-up
 * verifyCustomerEmailCode call succeeds — see that function's doc.
 *
 * Never call this from a client component — see the file header.
 */
export async function registerCustomerAccount(
  args: RegisterCustomerAccountArgs,
): Promise<CustomerRegisterOutcome> {
  const body: Record<string, string> = {
    email: args.email,
    password: args.password,
  };
  if (args.givenName) body.given_name = args.givenName;
  if (args.familyName) body.family_name = args.familyName;
  if (args.storeName) body.store_name = args.storeName;

  const res = await postToCustomerEndpoint("/auth/customer/register", body);

  if (!res.ok) {
    return { kind: "failed", code: await readErrorCode(res) };
  }

  let parsed: CustomerRegisterBody;
  try {
    parsed = (await res.json()) as CustomerRegisterBody;
  } catch {
    return { kind: "failed", code: "invalid_response_body" };
  }
  if (
    parsed.data &&
    typeof parsed.data.uid === "string" &&
    typeof parsed.data.email === "string"
  ) {
    return { kind: "created", uid: parsed.data.uid, email: parsed.data.email };
  }
  return { kind: "failed", code: "unrecognised_response_shape" };
}

interface VerifyCustomerEmailCodeArgs {
  uid: string;
  /** Cognito confirms by username (the email), not by uid. */
  email?: string;
  /** The 6-character code the shopper read out of their verification
   *  email. A live credential for the account — never logged, never
   *  echoed back in any outcome value, and never embedded in a thrown
   *  error (see AuthBffCustomerError's doc). */
  code: string;
}

/** Outcome of POST /auth/customer/verify-email. */
export type CustomerVerifyEmailOutcome =
  | { kind: "verified" }
  /**
   * `code` is one of marketplace-api's verify-email outcomes
   * (invalid_verification_code, ...) or an
   * `http_<status>`/`*_response_*` fallback for anything unrecognised.
   * Never rendered to the shopper verbatim — see
   * customer-signup-messages.ts.
   */
  | { kind: "failed"; code: string };

/**
 * verifyCustomerEmailCode submits {uid, code} to
 * POST /auth/customer/verify-email and returns the resulting outcome.
 *
 * The 2xx body ({"data":{"verified":true}}) carries no field the caller
 * needs beyond "it worked" — deliberately not parsed for anything past the
 * status check, so there is nothing in it to mishandle.
 *
 * Never call this from a client component — see the file header.
 */
export async function verifyCustomerEmailCode(
  args: VerifyCustomerEmailCodeArgs,
): Promise<CustomerVerifyEmailOutcome> {
  const body: Record<string, string> = { uid: args.uid, code: args.code };
  if (args.email) body.email = args.email;
  const res = await postToCustomerEndpoint("/auth/customer/verify-email", body);

  if (!res.ok) {
    return { kind: "failed", code: await readErrorCode(res) };
  }
  return { kind: "verified" };
}

/** Shared best-effort `{error}` field extraction for a non-2xx response. */
async function readErrorCode(res: Response): Promise<string> {
  let code = `http_${res.status}`;
  try {
    const errBody = (await res.json()) as { error?: string };
    if (typeof errBody.error === "string" && errBody.error) {
      code = errBody.error;
    }
  } catch {
    // Non-JSON error body — keep the http_<status> fallback code.
  }
  return code;
}

// ---------------------------------------------------------------------------
// Password reset: POST /auth/customer/forgot emails a code,
// POST /auth/customer/reset redeems it. forgot answers the same whether or
// not the account exists, so the form cannot enumerate shoppers.

/** Outcome of POST /auth/customer/{forgot,reset}. `code` is the server's
 *  error code (invalid_code, weak_password, too_many_attempts, ...) or an
 *  `http_<status>` fallback; never rendered verbatim. */
export type CustomerPasswordResetOutcome =
  | { kind: "ok" }
  | { kind: "failed"; code: string };

export async function requestCustomerPasswordReset(
  email: string,
  /** Names the store in the reset email (Cognito CustomMessage). */
  storeName?: string,
): Promise<CustomerPasswordResetOutcome> {
  const body: Record<string, string> = { email };
  if (storeName) body.store_name = storeName;
  const res = await postToCustomerEndpoint("/auth/customer/forgot", body);
  return res.ok ? { kind: "ok" } : { kind: "failed", code: await readErrorCode(res) };
}

export async function resetCustomerPassword(args: {
  email: string;
  /** The emailed code. A live credential: never logged. */
  code: string;
  newPassword: string;
}): Promise<CustomerPasswordResetOutcome> {
  const res = await postToCustomerEndpoint("/auth/customer/reset", {
    email: args.email,
    code: args.code,
    new_password: args.newPassword,
  });
  return res.ok ? { kind: "ok" } : { kind: "failed", code: await readErrorCode(res) };
}

// ---------------------------------------------------------------------------
// Google sign-in: marketplace-api's POST /auth/google/start and
// POST /auth/google/redeem (storefront engine). Success is {"data":{...}},
// failure {"error":"<code>"}. Neither the binding nor the handoff code is
// ever logged or put in an error.

export type CognitoGoogleStartOutcome =
  | { kind: "ok"; authUrl: string; binding: string }
  | { kind: "failed"; code: string };

export async function startCognitoGoogle(args: {
  storeSlug: string;
  returnTo: string;
}): Promise<CognitoGoogleStartOutcome> {
  const res = await postToCustomerEndpoint("/auth/google/start", {
    kind: "shopper",
    store_slug: args.storeSlug,
    return_to: args.returnTo,
  });
  if (!res.ok) return { kind: "failed", code: await readErrorCode(res) };
  try {
    const body = (await res.json()) as { data?: { auth_url?: unknown; binding?: unknown } };
    const { auth_url, binding } = body.data ?? {};
    if (typeof auth_url === "string" && auth_url && typeof binding === "string" && binding) {
      return { kind: "ok", authUrl: auth_url, binding };
    }
  } catch {
    // fall through
  }
  return { kind: "failed", code: "unrecognised_response_shape" };
}

export type CognitoGoogleRedeemOutcome =
  | { kind: "complete"; uid: string; email: string }
  | { kind: "failed"; code: string };

export async function redeemCognitoGoogle(args: {
  handoffCode: string;
  storeSlug: string;
  /** The m8_google_bind cookie: the code only redeems in the browser that started. */
  binding: string;
}): Promise<CognitoGoogleRedeemOutcome> {
  const res = await postToCustomerEndpoint("/auth/google/redeem", {
    handoff_code: args.handoffCode,
    store_slug: args.storeSlug,
    binding: args.binding,
  });
  if (!res.ok) return { kind: "failed", code: await readErrorCode(res) };
  try {
    const body = (await res.json()) as { data?: { uid?: unknown; email?: unknown } };
    const { uid, email } = body.data ?? {};
    if (typeof uid === "string" && uid && typeof email === "string" && email) {
      return { kind: "complete", uid, email };
    }
  } catch {
    // fall through
  }
  return { kind: "failed", code: "unrecognised_response_shape" };
}
