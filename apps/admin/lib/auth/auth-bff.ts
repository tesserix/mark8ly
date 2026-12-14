// Server-side typed client for auth-bff. Used from server actions only.
//
// The login endpoints mint session cookies which the caller is
// responsible for forwarding to the browser via Next's response headers.

import { config } from "@/lib/config";
import { parseLoginResponse, type LoginOutcome } from "./login-response";
import type {
  AuthenticationResponseJSON,
  PublicKeyCredentialRequestOptionsJSON,
} from "@simplewebauthn/browser";

const base = config.authBffUrl;

/**
 * The shared service-to-service secret the sign-in endpoints require in the
 * X-Internal-Auth header — the same scheme and the same env var this app
 * already uses for marketplace-api's internal routes (see
 * lib/api/marketplace-api.ts).
 *
 * /auth/login answers whether an {email, password} pair is valid, so
 * without this header it is a credential oracle over every merchant. This
 * module is imported from server actions only, so the header costs one
 * line — read from server config, never a NEXT_PUBLIC_* variable, which
 * would ship the secret to the browser bundle.
 *
 * Read at call time rather than module scope so a value injected after
 * module evaluation (and a test's stubbed env) is still seen.
 */
function internalAuthHeader(): Record<string, string> {
  const secret = process.env.MARKETPLACE_INTERNAL_AUTH_SECRET ?? "";
  return secret ? { "X-Internal-Auth": secret } : {};
}

export class AuthBffError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    /** Google callback only: the store a shopper attempt named, so the error can go back to that store. */
    public storeSlug?: string,
    public linkReturnTo?: string,
  ) {
    super(message);
  }
}

interface MFAChallengeResult {
  uid: string;
  email: string;
  tenant_id: string;
  /** Every Set-Cookie header auth-bff emitted, as an array. The
   *  mfa-challenge endpoint always sends two (the new m8_session plus a
   *  clear for m8_mfa_pending). The caller must forward ALL of them —
   *  `headers.get()` joins them with commas and breaks the parser. */
  setCookies: string[];
}

interface SwitchTenantResult {
  /** Set-Cookie header value from auth-bff. The caller forwards this
   *  to the browser response. */
  setCookie: string;
}

/**
 * Switches the current session's tenant id. Phase P: called from
 * the tenant switcher dropdown and from the accept-invite server
 * action after a successful role grant.
 *
 * The caller MUST forward its own session cookies via cookieHeader
 * so auth-bff can read the existing session and verify membership
 * against the target tenant.
 */
/**
 * Switches the current session's store id under the same tenant.
 * Phase Q.2 — used by the store switcher and by the "Add store"
 * flow after creating a new store so the user lands in the newly
 * created store immediately.
 */
export async function switchStore(
  storeId: string,
  cookieHeader: string,
): Promise<SwitchTenantResult> {
  const res = await fetch(`${base}/auth/switch-store`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Cookie: cookieHeader,
    },
    body: JSON.stringify({ store_id: storeId }),
    cache: "no-store",
  });

  if (!res.ok) {
    let body: { error?: string; message?: string } = {};
    try {
      body = await res.json();
    } catch {
      // ignore
    }
    throw new AuthBffError(
      res.status,
      body.error ?? "auth_bff_error",
      body.message ?? `HTTP ${res.status}`,
    );
  }
  const setCookie = res.headers.get("set-cookie") ?? "";
  return { setCookie };
}

export async function switchTenant(
  tenantId: string,
  cookieHeader: string,
): Promise<SwitchTenantResult> {
  const res = await fetch(`${base}/auth/switch-tenant`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Cookie: cookieHeader,
    },
    body: JSON.stringify({ tenant_id: tenantId }),
    cache: "no-store",
  });

  if (!res.ok) {
    let body: { error?: string; message?: string } = {};
    try {
      body = await res.json();
    } catch {
      // ignore
    }
    throw new AuthBffError(
      res.status,
      body.error ?? "auth_bff_error",
      body.message ?? `HTTP ${res.status}`,
    );
  }
  const setCookie = res.headers.get("set-cookie") ?? "";
  return { setCookie };
}

/**
 * completeEmailOTPChallenge finishes a sign-in that auth-bff challenged
 * with an emailed one-time code. The caller forwards the pending cookie
 * the login step set, plus the 6-digit code from the email. On success
 * auth-bff mints the real session cookie and clears the pending one.
 */
export async function completeEmailOTPChallenge(
  code: string,
  cookieHeader: string,
): Promise<{ uid: string; tenant_id: string; setCookies: string[] }> {
  const res = await fetch(`${base}/auth/otp/verify`, {
    method: "POST",
    headers: { "Content-Type": "application/json", Cookie: cookieHeader },
    body: JSON.stringify({ code }),
    cache: "no-store",
  });
  if (!res.ok) {
    let body: { error?: string; message?: string } = {};
    try {
      body = await res.json();
    } catch {
      // ignore
    }
    throw new AuthBffError(
      res.status,
      body.error ?? `http_${res.status}`,
      body.message ?? `HTTP ${res.status}`,
    );
  }
  const body = (await res.json()) as { uid: string; tenant_id: string };
  return {
    uid: body.uid,
    tenant_id: body.tenant_id,
    setCookies: readAllSetCookies(res),
  };
}

/** resendEmailOTP asks auth-bff for a fresh code on the same pending
 *  session. Rate limited upstream (429), which the caller surfaces. */
export async function resendEmailOTP(cookieHeader: string): Promise<void> {
  const res = await fetch(`${base}/auth/otp/resend`, {
    method: "POST",
    headers: { Cookie: cookieHeader },
    cache: "no-store",
  });
  if (!res.ok) {
    let body: { error?: string; message?: string } = {};
    try {
      body = await res.json();
    } catch {
      // ignore
    }
    throw new AuthBffError(
      res.status,
      body.error ?? `http_${res.status}`,
      body.message ?? `HTTP ${res.status}`,
    );
  }
}

// readAllSetCookies returns every Set-Cookie header auth-bff sent.
// Uses the Undici-specific `getSetCookie()` when present (Node 18+
// stable fetch), falling back to parsing the joined `.get()` value
// on older environments.
function readAllSetCookies(res: Response): string[] {
  const h = res.headers as unknown as {
    getSetCookie?: () => string[];
  };
  if (typeof h.getSetCookie === "function") {
    return h.getSetCookie();
  }
  const raw = res.headers.get("set-cookie");
  return raw ? [raw] : [];
}

/**
 * completeMFAChallenge finishes a sign-in that required a second
 * factor. The caller must forward the m8_mfa_pending cookie the
 * browser received from the login step via cookieHeader, plus the
 * 6-digit TOTP code the user typed. On success auth-bff returns the
 * full session cookie, which the caller forwards to the browser.
 */
export interface LinkedProvider {
  providerId: string;
  email?: string;
  passwordRemovalPending?: boolean;
}

export async function getMyProviders(
  cookieHeader: string,
): Promise<{ providers: LinkedProvider[] }> {
  const res = await fetch(`${base}/auth/me/providers`, {
    method: "GET",
    headers: {
      Cookie: cookieHeader,
    },
    cache: "no-store",
  });
  if (!res.ok) {
    let body: { error?: string; message?: string } = {};
    try {
      body = await res.json();
    } catch {
      // ignore
    }
    throw new AuthBffError(
      res.status,
      body.error ?? `http_${res.status}`,
      body.message ?? `HTTP ${res.status}`,
    );
  }
  const wrapper = (await res.json()) as {
    data: { providers: { provider_id: string; email?: string; password_removal_pending?: boolean }[] };
  };
  return {
    providers: wrapper.data.providers.map((p) => ({
      providerId: p.provider_id,
      email: p.email,
      ...(p.password_removal_pending ? { passwordRemovalPending: true } : {}),
    })),
  };
}

export async function completeMFAChallenge(
  code: string,
  cookieHeader: string,
): Promise<MFAChallengeResult> {
  const res = await fetch(`${base}/auth/mfa-challenge`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Cookie: cookieHeader,
    },
    body: JSON.stringify({ code }),
    cache: "no-store",
  });

  if (!res.ok) {
    let body: { error?: string; message?: string } = {};
    try {
      body = await res.json();
    } catch {
      // ignore
    }
    throw new AuthBffError(
      res.status,
      body.error ?? "auth_bff_error",
      body.message ?? `HTTP ${res.status}`,
    );
  }

  const body = (await res.json()) as {
    data: { user_id: string; email: string; tenant_id: string };
  };
  return {
    uid: body.data.user_id,
    email: body.data.email,
    tenant_id: body.data.tenant_id,
    setCookies: readAllSetCookies(res),
  };
}

interface PasswordLoginRequest {
  email: string;
  password: string;
  /** Omitted lets marketplace-api pick the account's first tenant. */
  workspaceTenant?: string;
  /** Forwarded to marketplace-api for device fingerprinting and the
   *  email-OTP rate limiter: dropping them would fingerprint every user
   *  identically, so they MUST be forwarded whenever the caller has them. */
  userAgent?: string;
  forwardedFor?: string;
  /** The browser's CloudFront-Viewer-Country / CF-IPCountry; the new-device guard reads them. */
  viewerCountry?: string;
  cfIpCountry?: string;
}

/**
 * passwordLogin signs in with email + password at marketplace-api's
 * POST /auth/login (Cognito). A completed sign-in answers
 * {data:{uid,email,tenant_id}} with the session cookie and no callback_url;
 * a step-up answers the same envelope with mfa_required / email_otp_required
 * and only a pending cookie. `uid` is returned on both so the caller can
 * look up the account's other tenants.
 */
/** The browser's device headers marketplace-api's new-device guard reads. */
type DeviceHeaders = Pick<PasswordLoginRequest, "userAgent" | "forwardedFor" | "viewerCountry" | "cfIpCountry">;

function deviceRequestHeaders(req: DeviceHeaders): Record<string, string> {
  const headers: Record<string, string> = {
    "Content-Type": "application/json",
    ...internalAuthHeader(),
  };
  if (req.userAgent) headers["User-Agent"] = req.userAgent;
  if (req.forwardedFor) headers["X-Forwarded-For"] = req.forwardedFor;
  if (req.viewerCountry) headers["CloudFront-Viewer-Country"] = req.viewerCountry;
  if (req.cfIpCountry) headers["CF-IPCountry"] = req.cfIpCountry;
  return headers;
}

export async function passwordLogin(
  req: PasswordLoginRequest,
): Promise<LoginOutcome & { uid: string; setCookies: string[] }> {
  const headers = deviceRequestHeaders(req);

  const res = await fetch(`${base}/auth/login`, {
    method: "POST",
    headers,
    body: JSON.stringify({
      email: req.email,
      password: req.password,
      ...(req.workspaceTenant ? { workspace_tenant: req.workspaceTenant } : {}),
    }),
    cache: "no-store",
  });

  if (!res.ok) {
    let body: { error?: string; message?: string } = {};
    try {
      body = await res.json();
    } catch {
      // ignore
    }
    throw new AuthBffError(
      res.status,
      body.error ?? "auth_bff_error",
      body.message ?? `HTTP ${res.status}`,
    );
  }

  const body = (await res.json()) as { data?: { uid?: unknown } };
  const outcome = parseLoginResponse(body);
  const uid = typeof body.data?.uid === "string" ? body.data.uid : "";
  return { ...outcome, uid, setCookies: readAllSetCookies(res) };
}

/**
 * passkeyLoginBegin starts a discoverable passkey sign-in at marketplace-api's
 * POST /auth/passkey/login/begin for the admin page's origin. A 404 means
 * passkeys are off on this stage (the routes are not mounted).
 */
export async function passkeyLoginBegin(
  req: { origin: string } & DeviceHeaders,
): Promise<{ challengeId: string; options: PublicKeyCredentialRequestOptionsJSON }> {
  const res = await fetch(`${base}/auth/passkey/login/begin`, {
    method: "POST",
    headers: deviceRequestHeaders(req),
    body: JSON.stringify({ origin: req.origin }),
    cache: "no-store",
  });
  if (!res.ok) throw await googleError(res);
  const body = (await res.json()) as {
    data?: { challenge_id?: unknown; options?: { publicKey?: PublicKeyCredentialRequestOptionsJSON } };
  };
  // go-webauthn wraps the request options as {publicKey: {...}}.
  const challengeId = body.data?.challenge_id;
  const options = body.data?.options?.publicKey;
  if (typeof challengeId !== "string" || !challengeId || !options) {
    throw new AuthBffError(res.status, "unrecognised_response_shape", "passkey begin: no challenge_id/options");
  }
  return { challengeId, options };
}

/**
 * passkeyLoginFinish verifies the assertion at POST /auth/passkey/login/finish,
 * which answers exactly like /auth/login: the same body and Set-Cookie headers.
 * An empty `device` lets marketplace-api name the device from the User-Agent.
 */
export async function passkeyLoginFinish(
  req: { challengeId: string; credential: AuthenticationResponseJSON; device: string } & DeviceHeaders,
): Promise<LoginOutcome & { uid: string; setCookies: string[] }> {
  const res = await fetch(`${base}/auth/passkey/login/finish`, {
    method: "POST",
    headers: deviceRequestHeaders(req),
    body: JSON.stringify({ challenge_id: req.challengeId, credential: req.credential, device: req.device }),
    cache: "no-store",
  });
  if (!res.ok) throw await googleError(res);
  const body = (await res.json()) as { data?: { uid?: unknown } };
  const outcome = parseLoginResponse(body);
  const uid = typeof body.data?.uid === "string" ? body.data.uid : "";
  return { ...outcome, uid, setCookies: readAllSetCookies(res) };
}

/**
 * passkeyManage calls one of marketplace-api's cookie-session /auth/passkeys
 * routes (list, register begin/finish, rename, remove) as the signed-in user
 * and answers the `data` payload, or null for a 204.
 */
export async function passkeyManage<T>(
  cookieHeader: string,
  method: "GET" | "POST" | "PATCH" | "DELETE",
  path: string,
  body?: unknown,
): Promise<T | null> {
  const res = await fetch(`${base}/auth/passkeys${path}`, {
    method,
    headers: { "Content-Type": "application/json", ...internalAuthHeader(), Cookie: cookieHeader },
    ...(body === undefined ? {} : { body: JSON.stringify(body) }),
    cache: "no-store",
  });
  if (!res.ok) throw await googleError(res);
  if (res.status === 204) return null;
  return ((await res.json()) as { data?: T }).data ?? null;
}

// ---------------------------------------------------------------------------
// Google sign-in on the Cognito stack: marketplace-api holds the Google
// client, seals the OAuth state and does the code exchange. Errors are
// {"error":"<code>"} plus "store_slug" when a shopper's state named a store.
// The passkey routes answer errors in the same {"error":"<code>"} shape.

async function googleError(res: Response): Promise<AuthBffError> {
  let body: { error?: unknown; store_slug?: unknown; link_return_to?: unknown } = {};
  try {
    body = await res.json();
  } catch {
    // ignore
  }
  const code = typeof body.error === "string" ? body.error : `http_${res.status}`;
  const storeSlug = typeof body.store_slug === "string" ? body.store_slug : undefined;
  return new AuthBffError(res.status, code, `HTTP ${res.status}`, storeSlug, typeof body.link_return_to === "string" ? body.link_return_to : undefined);
}

/** POST /auth/google/start for a seller. `binding` goes in the m8_google_bind cookie. */
export async function googleStart(returnTo?: string): Promise<{ authUrl: string; binding: string }> {
  const res = await fetch(`${base}/auth/google/start`, {
    method: "POST",
    headers: { "Content-Type": "application/json", ...internalAuthHeader() },
    body: JSON.stringify({ kind: "seller", ...(returnTo ? { return_to: returnTo } : {}) }),
    cache: "no-store",
  });
  if (!res.ok) throw await googleError(res);
  const body = (await res.json()) as { data?: { auth_url?: unknown; binding?: unknown } };
  const authUrl = body.data?.auth_url;
  const binding = body.data?.binding;
  if (typeof authUrl !== "string" || !authUrl || typeof binding !== "string" || !binding) {
    throw new AuthBffError(res.status, "unrecognised_response_shape", "google start: no auth_url/binding");
  }
  return { authUrl, binding };
}

export async function googleLinkStart(
  cookieHeader: string,
  returnTo: string,
): Promise<{ authUrl: string; binding: string }> {
  const res = await fetch(`${base}/auth/google/start`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      ...internalAuthHeader(),
      Cookie: cookieHeader,
    },
    body: JSON.stringify({ kind: "seller_link", return_to: returnTo }),
    cache: "no-store",
    signal: AbortSignal.timeout(15000),
  });
  if (!res.ok) throw await googleError(res);
  const body = (await res.json()) as {
    data?: { auth_url?: unknown; binding?: unknown };
  };
  if (
    typeof body.data?.auth_url !== "string" ||
    !body.data.auth_url ||
    typeof body.data.binding !== "string" ||
    !body.data.binding
  )
    throw new AuthBffError(
      502,
      "unrecognised_response_shape",
      "Invalid Google start response",
    );
  return { authUrl: body.data.auth_url, binding: body.data.binding };
}

export type GoogleCallbackResult =
  | { kind: "linked"; returnTo: string }
  | {kind:"link_cancelled";returnTo:string}
  | { kind: "seller"; returnTo: string; login: LoginOutcome & { uid: string; setCookies: string[] } }
  | { kind: "shopper"; storeSlug: string; returnTo: string; handoffCode: string };

/**
 * POST /auth/google/callback. A seller answer is a /auth/login answer
 * (same Set-Cookie, same step-up flags); a shopper answer carries a
 * single-use handoff code for the store and sets no cookie.
 */
export async function googleCallback(
  req: { code: string; state: string; binding: string; cancelled?: boolean; cookieHeader?: string } & DeviceHeaders,
): Promise<GoogleCallbackResult> {
  const res = await fetch(`${base}/auth/google/callback`, {
    method: "POST",
    headers: { ...deviceRequestHeaders(req), ...(req.cookieHeader ? { Cookie: req.cookieHeader } : {}) },
    body: JSON.stringify({ code: req.code, state: req.state, binding: req.binding, ...(req.cancelled ? {cancelled:true} : {}) }),
    cache: "no-store",
  });
  if (!res.ok) throw await googleError(res);

  const body = (await res.json()) as { data?: Record<string, unknown> };
  const data = body.data ?? {};
  const returnTo = typeof data.return_to === "string" ? data.return_to : "";
  if (data.kind === "linked" || data.kind === "link_cancelled") return { kind: data.kind, returnTo };
  if (data.kind === "shopper") {
    const storeSlug = typeof data.store_slug === "string" ? data.store_slug : "";
    const handoffCode = typeof data.handoff_code === "string" ? data.handoff_code : "";
    if (!storeSlug || !handoffCode) {
      throw new AuthBffError(res.status, "unrecognised_response_shape", "google callback: shopper without code");
    }
    return { kind: "shopper", storeSlug, returnTo, handoffCode };
  }
  if (data.kind !== "seller") {
    throw new AuthBffError(res.status, "unrecognised_response_shape", "google callback: unknown kind");
  }
  const outcome = parseLoginResponse(body);
  const uid = typeof data.uid === "string" ? data.uid : "";
  return { kind: "seller", returnTo, login: { ...outcome, uid, setCookies: readAllSetCookies(res) } };
}
