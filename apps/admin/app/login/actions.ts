"use server";

// Server actions for the admin /login page.
//
// The client submits email + password to signInWithPassword, which posts
// them to marketplace-api's /auth/login (Cognito) and forwards the
// resulting Set-Cookie back to the browser response.

import { cookies, headers } from "next/headers";
import { cognitoGoogleSignIn } from "@/lib/config";

import {
  completeEmailOTPChallenge,
  resendEmailOTP,
  completeMFAChallenge,
  passwordLogin,
  passkeyLoginBegin,
  passkeyLoginFinish,
  googleCallback,
  AuthBffError,
} from "@/lib/auth/auth-bff";
import type {
  AuthenticationResponseJSON,
  PublicKeyCredentialRequestOptionsJSON,
} from "@simplewebauthn/browser";
import { loginErrorMessage, type LoginOutcome } from "@/lib/auth/login-response";
import { passkeyOfferCookie } from "@/lib/auth/passkey-offer";
import { listMemberTenants, PlatformApiError } from "@/lib/api/platform-api";

type Result<T> =
  | { ok: true; data: T }
  | { ok: false; code: string; message: string };

function fail(err: unknown): { ok: false; code: string; message: string } {
  if (err instanceof PlatformApiError || err instanceof AuthBffError) {
    // auth-bff / marketplace-api answer a refused sign-in with a bare code and
    // no message, so without this the fallback "HTTP 401" is what the merchant read.
    const message =
      loginErrorMessage(err.code) ??
      (/^HTTP \d+$/.test(err.message)
        ? "Something went wrong. Please try again."
        : err.message);
    return { ok: false, code: err.code, message };
  }
  // An error we didn't anticipate (e.g. a thrown LoginResponseError from
  // parseLoginResponse) must never surface as user-facing copy — that
  // leaks internal error shapes/messages to the browser. Log the detail
  // server-side and hand the client a generic message instead.
  console.error("login action failed with an unexpected error", err);
  return {
    ok: false,
    code: "unknown",
    message: "Something went wrong. Please try again.",
  };
}

interface SignInSuccess {
  tenantId: string;
  // true when the user has more than one tenant and the UI should
  // redirect them to /pick-tenant after the initial dashboard land.
  // The initial tenant is the first one returned by platform-api's
  // /users/me/tenants (priority: owner first, then by created_at).
  multipleTenants: boolean;
  // true when the user has MFA enabled — the signIn flow wrote the
  // short-lived m8_mfa_pending cookie instead of a real session.
  // The UI must collect a 6-digit code and call confirmMFALogin
  // before treating the sign-in as complete.
  mfaRequired: boolean;
  // true when the sign-in came from an unrecognised device and auth-bff
  // emailed a one-time code, writing only a PENDING cookie. Treating
  // this as success redirects into a middleware bounce back to /login
  // with no error — the UI must collect the code and call
  // confirmEmailOTPLogin.
  emailOtpRequired: boolean;
}

/**
 * signInWithPassword: email + password straight to marketplace-api's
 * POST /auth/login, which checks the password with Cognito and mints the
 * session itself.
 *
 * No workspace_tenant is sent: tenant membership is keyed by user id, which
 * is unknown until the password is checked, so marketplace-api picks the
 * account's first tenant and the middleware switches to the slug host's
 * tenant on arrival. The browser's user agent, IP and country headers are
 * forwarded for the device guard: without them every user would collapse
 * onto one device fingerprint and one email-OTP rate-limit bucket.
 */
export interface SignInWithPasswordInput {
  email: string;
  password: string;
}

export async function signInWithPassword(
  input: SignInWithPasswordInput,
): Promise<Result<SignInSuccess>> {
  try {
    const h = await headers();
    const outcome = await passwordLogin({
      email: input.email,
      password: input.password,
      ...deviceHeaders(h),
    });
    return await offerPasskeyOnSuccess(await mapCognitoLogin(outcome));
  } catch (err) {
    return fail(err);
  }
}

// offerPasskeyOnSuccess sets the "add a passkey" offer cookie once a
// non-passkey sign-in is complete (a step-up sets it when its code is accepted).
async function offerPasskeyOnSuccess<T extends Result<SignInSuccess>>(r: T): Promise<T> {
  if (r.ok && !r.data.mfaRequired && !r.data.emailOtpRequired) await offerPasskey();
  return r;
}

async function offerPasskey(): Promise<void> {
  (await cookies()).set(passkeyOfferCookie(600));
}

// The browser's device headers, forwarded for the new-device guard exactly as signInWithPassword does.
function deviceHeaders(h: Awaited<ReturnType<typeof headers>>) {
  return {
    userAgent: h.get("user-agent") ?? undefined,
    forwardedFor: process.env.ORIGIN_GUARD_REQUIRED === "true"
      ? h.get("x-mark8ly-viewer-ip") ?? undefined
      : h.get("x-forwarded-for") ?? undefined,
    viewerCountry: h.get("cloudfront-viewer-country") ?? undefined,
    cfIpCountry: h.get("cf-ipcountry") ?? undefined,
  };
}

const PASSKEY_FAILED = "That passkey didn't work. Try again or use your password.";

/**
 * beginPasskeySignIn starts a passkey sign-in for this page's origin. Code
 * "not_found" means passkeys are off on this stage; the form hides its button.
 */
export async function beginPasskeySignIn(): Promise<
  Result<{ challengeId: string; options: PublicKeyCredentialRequestOptionsJSON }>
> {
  try {
    const h = await headers();
    const host = h.get("x-forwarded-host") ?? h.get("host") ?? "";
    const origin = h.get("origin") ?? `https://${host}`;
    return { ok: true, data: await passkeyLoginBegin({ origin, ...deviceHeaders(h) }) };
  } catch (err) {
    if (err instanceof AuthBffError && err.status === 404) {
      return { ok: false, code: "not_found", message: "" };
    }
    if (err instanceof AuthBffError) return { ok: false, code: err.code, message: PASSKEY_FAILED };
    return fail(err);
  }
}

/**
 * finishPasskeySignIn verifies the assertion and then goes through
 * mapCognitoLogin exactly like signInWithPassword, so step-ups, the store
 * picker and the form's returnUrl handling behave the same.
 */
export async function finishPasskeySignIn(input: {
  challengeId: string;
  credential: AuthenticationResponseJSON;
}): Promise<Result<SignInSuccess>> {
  try {
    const h = await headers();
    const outcome = await passkeyLoginFinish({
      challengeId: input.challengeId,
      credential: input.credential,
      device: "",
      ...deviceHeaders(h),
    });
    return await mapCognitoLogin(outcome);
  } catch (err) {
    // A refused or expired assertion is a passkey failure, not "Incorrect email or password."
    if (
      err instanceof AuthBffError &&
      ["invalid_credentials", "challenge_expired", "verification_failed", "origin_not_allowed"].includes(err.code)
    ) {
      return { ok: false, code: err.code, message: PASSKEY_FAILED };
    }
    return fail(err);
  }
}

/**
 * mapCognitoLogin is the post-login outcome handling shared by a Cognito
 * password sign-in and a Google seller sign-in (both are marketplace-api
 * /auth/login answers): forward the cookies, flag step-ups, and look up
 * whether the account needs the tenant picker.
 */
async function mapCognitoLogin(
  outcome: LoginOutcome & { uid: string; setCookies: string[] },
): Promise<Result<SignInSuccess>> {
  // Only the picker-vs-dashboard choice rides on this; a failed lookup
  // must not fail a sign-in whose cookie is already minted.
  const tenants = outcome.uid
    ? await listMemberTenants(outcome.uid).catch(() => [])
    : [];
  const tenantId = outcome.kind === "complete" ? (outcome.tenantId ?? "") : "";
  return await mapOutcome(outcome, tenantId, tenants.length > 1);
}

export type CognitoGoogleResult =
  | { ok: true; kind: "linked"; returnTo: string }
  | {ok:true;kind:"link_cancelled";returnTo:string}
  | { ok: true; kind: "seller"; returnTo: string; data: SignInSuccess }
  | { ok: true; kind: "shopper"; storeSlug: string; returnTo: string; handoffCode: string }
  | { ok: false; code: string; storeSlug?: string; linkReturnTo?: string };

/**
 * finishCognitoGoogleSignIn is the Cognito-stack Google callback's call to
 * marketplace-api (app/auth/google/callback/route.ts). A seller answer goes
 * through mapCognitoLogin exactly like a password sign-in; a shopper answer
 * is passed back for the route to hand to the store. The browser's device
 * headers are forwarded for the new-device guard, as signInWithPassword does.
 */
export async function finishCognitoGoogleSignIn(input: {
  code: string;
  state: string;
  binding: string;
  cancelled?: boolean;
}): Promise<CognitoGoogleResult> {
  // Also callable as a server action: refuse when the flow is off, like the route.
  if (!cognitoGoogleSignIn) return { ok: false, code: "internal_error" };
  try {
    const h = await headers();
    const cookieHeader = (await cookies()).getAll().map(c => `${c.name}=${c.value}`).join("; ");
    const result = await googleCallback({
      ...input,
      cookieHeader,
      userAgent: h.get("user-agent") ?? undefined,
      forwardedFor: process.env.ORIGIN_GUARD_REQUIRED === "true"
        ? h.get("x-mark8ly-viewer-ip") ?? undefined
        : h.get("x-forwarded-for") ?? undefined,
      viewerCountry: h.get("cloudfront-viewer-country") ?? undefined,
      cfIpCountry: h.get("cf-ipcountry") ?? undefined,
    });
    if (result.kind === "shopper" || result.kind === "linked" || result.kind === "link_cancelled") return { ok: true, ...result };
    const mapped = await offerPasskeyOnSuccess(await mapCognitoLogin(result.login));
    if (!mapped.ok) return { ok: false, code: mapped.code };
    return { ok: true, kind: "seller", returnTo: result.returnTo, data: mapped.data };
  } catch (err) {
    if (err instanceof AuthBffError) {
      return { ok: false, code: err.code, ...(err.storeSlug ? { storeSlug: err.storeSlug } : {}), ...(err.linkReturnTo ? { linkReturnTo: err.linkReturnTo } : {}) };
    }
    console.error("google callback failed with an unexpected error", err);
    return { ok: false, code: "internal_error" };
  }
}

/**
 * mapOutcome forwards whatever cookies marketplace-api minted (only a
 * pending one, for a step-up outcome) and maps a `LoginOutcome` onto the
 * `Result<SignInSuccess>` shape the login form reads.
 */
async function mapOutcome(
  outcome: LoginOutcome & { setCookies: string[] },
  tenantId: string,
  multipleTenants: boolean,
): Promise<Result<SignInSuccess>> {
  await applySetCookies(outcome.setCookies);

  switch (outcome.kind) {
    case "complete":
      return {
        ok: true,
        data: {
          tenantId,
          multipleTenants,
          mfaRequired: false,
          emailOtpRequired: false,
        },
      };
    case "mfa_required":
      return {
        ok: true,
        data: { tenantId, multipleTenants, mfaRequired: true, emailOtpRequired: false },
      };
    case "email_otp_required":
      return {
        ok: true,
        data: { tenantId, multipleTenants, mfaRequired: false, emailOtpRequired: true },
      };
    default: {
      const _exhaustive: never = outcome;
      throw new Error(`unhandled LoginOutcome kind: ${JSON.stringify(_exhaustive)}`);
    }
  }
}

/**
 * confirmMFALogin finishes a two-factor sign-in. The client already
 * has the m8_mfa_pending cookie from the preceding signIn call; we
 * forward it to auth-bff /auth/mfa-challenge along with the 6-digit
 * code. On success auth-bff mints the real session cookie which we
 * set on the response.
 */
export async function confirmMFALogin(
  code: string,
): Promise<Result<{ tenantId: string }>> {
  try {
    if (!code.trim()) {
      return {
        ok: false,
        code: "invalid_code",
        message: "Enter the 6-digit code from your authenticator app.",
      };
    }
    const c = await cookies();
    const cookieHeader = c
      .getAll()
      .map((x) => `${x.name}=${x.value}`)
      .join("; ");
    const result = await completeMFAChallenge(code.trim(), cookieHeader);
    for (const raw of result.setCookies) {
      const parsed = parseSetCookie(raw);
      if (parsed) {
        c.set({
          name: parsed.name,
          value: parsed.value,
          path: parsed.path ?? "/",
          domain: parsed.domain,
          httpOnly: parsed.httpOnly,
          secure: parsed.secure,
          sameSite: "lax",
          maxAge: parsed.maxAge,
        });
      }
    }
    await offerPasskey();
    return { ok: true, data: { tenantId: result.tenant_id } };
  } catch (err) {
    return fail(err);
  }
}

/**
 * confirmEmailOTPLogin finishes a sign-in that auth-bff challenged with
 * an emailed code. Mirrors confirmMFALogin: the browser already holds
 * the pending cookie from signIn, we forward it with the code, and set
 * whatever cookies auth-bff mints in return.
 */
export async function confirmEmailOTPLogin(
  code: string,
): Promise<Result<{ tenantId: string }>> {
  try {
    const trimmed = code.trim();
    if (!trimmed) {
      return {
        ok: false,
        code: "invalid_code",
        message: "Enter the 6-digit code we emailed you.",
      };
    }
    const c = await cookies();
    const cookieHeader = c
      .getAll()
      .map((x) => `${x.name}=${x.value}`)
      .join("; ");
    const result = await completeEmailOTPChallenge(trimmed, cookieHeader);
    for (const raw of result.setCookies) {
      const parsed = parseSetCookie(raw);
      if (parsed) {
        c.set({
          name: parsed.name,
          value: parsed.value,
          path: parsed.path ?? "/",
          domain: parsed.domain,
          httpOnly: parsed.httpOnly,
          secure: parsed.secure,
          sameSite: "lax",
          maxAge: parsed.maxAge,
        });
      }
    }
    await offerPasskey();
    return { ok: true, data: { tenantId: result.tenant_id } };
  } catch (err) {
    return fail(err);
  }
}

/** resendEmailOTPCode asks for a fresh emailed code on the same pending
 *  session. A 429 here means the rate limit tripped — waiting is the
 *  only way out, so the message must not tell the user to retry. */
export async function resendEmailOTPCode(): Promise<Result<null>> {
  try {
    const c = await cookies();
    const cookieHeader = c
      .getAll()
      .map((x) => `${x.name}=${x.value}`)
      .join("; ");
    await resendEmailOTP(cookieHeader);
    return { ok: true, data: null };
  } catch (err) {
    return fail(err);
  }
}

// applySetCookies forwards every Set-Cookie header marketplace-api emitted
// to the browser response (via mapOutcome).
async function applySetCookies(setCookies: string[]): Promise<void> {
  if (!setCookies.length) return;
  const c = await cookies();
  for (const raw of setCookies) {
    const parsed = parseSetCookie(raw);
    if (parsed) {
      c.set({
        name: parsed.name,
        value: parsed.value,
        path: parsed.path ?? "/",
        domain: parsed.domain,
        httpOnly: parsed.httpOnly,
        secure: parsed.secure,
        sameSite: "lax",
        maxAge: parsed.maxAge,
      });
    }
  }
}

// parseSetCookie pulls the bits next/headers cookies().set() needs out of
// a Set-Cookie header. Minimal parser — only the attributes auth-bff emits.
function parseSetCookie(raw: string): {
  name: string;
  value: string;
  path?: string;
  domain?: string;
  httpOnly: boolean;
  secure: boolean;
  maxAge?: number;
} | null {
  const parts = raw.split(";").map((p) => p.trim());
  const [first, ...attrs] = parts;
  if (!first || !first.includes("=")) return null;
  const eq = first.indexOf("=");
  const name = first.slice(0, eq);
  const value = first.slice(eq + 1);

  const out = {
    name,
    value,
    httpOnly: false,
    secure: false,
  } as {
    name: string;
    value: string;
    path?: string;
    domain?: string;
    httpOnly: boolean;
    secure: boolean;
    maxAge?: number;
  };
  for (const attr of attrs) {
    const lower = attr.toLowerCase();
    if (lower === "httponly") out.httpOnly = true;
    else if (lower === "secure") out.secure = true;
    else if (lower.startsWith("path=")) out.path = attr.slice(5);
    else if (lower.startsWith("domain=")) out.domain = attr.slice(7);
    else if (lower.startsWith("max-age=")) out.maxAge = parseInt(attr.slice(8), 10);
  }
  return out;
}
