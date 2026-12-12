// Google's redirect target on the Cognito stack (GOOGLE_REDIRECT_URL =
// https://admin.<base>/auth/google/callback), for sellers AND shoppers:
// marketplace-api's sealed state says which. This route only carries the
// code, the state and the m8_google_bind cookie to marketplace-api's
// POST /auth/google/callback and acts on the answer:
//
//   seller  -> the same outcome handling as a password sign-in
//              (finishCognitoGoogleSignIn -> mapCognitoLogin): session or
//              pending cookie forwarded, then the code step, the tenant
//              picker, or the return_to marketplace-api already validated.
//   shopper -> 303 to https://<slug>.<base>/auth/google/finish with the
//              30-second handoff code; the storefront redeems it.
//
// The binding cookie is cleared on every branch except a shopper success:
// the store's finish route must present it to redeem the handoff code (and
// clears it there).

import { parseCLIBrowserRequest } from "@/lib/auth/cli-browser";
import { cookies } from "next/headers";
import { NextResponse } from "next/server";
import { finishCognitoGoogleSignIn } from "@/app/login/actions";
import { cognitoGoogleSignIn } from "@/lib/config";
import { GOOGLE_BIND_COOKIE, googleBindCookie } from "@/lib/auth/google-sign-in-admin";
import { classifyAdminHost } from "@/lib/auth/host-policy";
import { sanitizeReturnUrl } from "@/lib/auth/sanitize-return-url";

export const runtime = "nodejs";
export const dynamic = "force-dynamic";

const SLUG = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/;

export async function GET(req: Request): Promise<Response> {
  if (!cognitoGoogleSignIn) return new NextResponse(null, { status: 404 });

  const url = new URL(req.url);
  const host = req.headers.get("x-forwarded-host") ?? req.headers.get("host") ?? url.host;
  const proto =
    req.headers.get("x-forwarded-proto") ??
    (host.startsWith("localhost") || host.startsWith("127.") ? "http" : "https");
  const origin = `${proto}://${host}`;
  // Stores live beside this host: admin.<base> -> <slug>.<base>.
  const storeBase = host.startsWith("admin.") ? host.slice("admin.".length) : "";

  const jar = await cookies();
  const binding = jar.get(GOOGLE_BIND_COOKIE)?.value ?? "";
  const clearBinding = () => jar.set(googleBindCookie("", 0));

  // Every call carries `error` or `challenge`, which is what lets canonical
  // /login past middleware's no-returnUrl 404.
  function toLogin(params: Record<string, string>): Response {
    const q = new URLSearchParams(params);
    return NextResponse.redirect(`${origin}/login?${q.toString()}`, { status: 303 });
  }

  function fail(code: string, storeSlug?: string): Response {
    clearBinding();
    if (storeSlug && SLUG.test(storeSlug) && storeBase) {
      const q = new URLSearchParams({ error: code });
      return NextResponse.redirect(`https://${storeSlug}.${storeBase}/sign-in?${q.toString()}`, {
        status: 303,
      });
    }
    return toLogin({ error: code });
  }

  const cancelled = url.searchParams.has("error");

  const code = url.searchParams.get("code") ?? "";
  const state = url.searchParams.get("state") ?? "";
  // No binding means this browser did not start the attempt: refuse here
  // rather than spend a backend call on a certain invalid_state.
  if ((!code && !cancelled) || !state || !binding) return fail("invalid_state");

  const result = await finishCognitoGoogleSignIn({ code, state, binding, ...(cancelled?{cancelled:true}:{}) });
  if (!result.ok) {
    if (result.linkReturnTo) {
      const safe = sanitizeReturnUrl(result.linkReturnTo);
      if (safe) {
        const target = new URL(safe);
        if (
          target.pathname === "/settings/security" &&
          classifyAdminHost(target.host).kind !== "unknown"
        ) {
          clearBinding();
          target.searchParams.set("google_link_error", result.code);
          return NextResponse.redirect(target, { status: 303 });
        }
      }
    }
    return fail(result.code, result.storeSlug);
  }

  if (result.kind === "shopper") {
    if (!SLUG.test(result.storeSlug) || !storeBase) return fail("internal_error");
    const storeHost = `${result.storeSlug}.${storeBase}`;
    // Defence in depth: marketplace-api already limits return_to to the store's host.
    const shopperReturn = sameHost(result.returnTo, storeHost) ? result.returnTo : `https://${storeHost}/`;
    const q = new URLSearchParams({ code: result.handoffCode, return_to: shopperReturn });
    return NextResponse.redirect(
      `https://${result.storeSlug}.${storeBase}/auth/google/finish?${q.toString()}`,
      { status: 303 },
    );
  }
  clearBinding();

  if (result.kind === "linked" || result.kind === "link_cancelled") {
    const target = sanitizeReturnUrl(result.returnTo);
    if (!target) return fail("invalid_state");
    const destination = new URL(target);
    if (
      destination.pathname !== "/settings/security" ||
      classifyAdminHost(destination.host).kind === "unknown"
    )
      return fail("invalid_state");
    destination.searchParams.set(result.kind === "linked" ? "google_linked" : "google_link_cancelled", "1");
    return NextResponse.redirect(destination, { status: 303 });
  }

  // Seller. Like the password form's goToDestination, a return_to on a
  // store's own admin host wins; otherwise a multi-store account picks.
  const { data } = result;
  // Defence in depth: only an admin host survives (marketplace-api checked it too).
  let returnTo = "";
  let returnHost = "";
  try {
    const host = new URL(result.returnTo).host;
    if (sanitizeReturnUrl(result.returnTo) && classifyAdminHost(host).kind !== "unknown") {
      returnTo = result.returnTo;
      returnHost = host;
    }
  } catch {
    // empty return_to -> treated as no specific store
  }
  const cliConnection = isCLIConnectionReturn(returnTo, origin);
  const pick = data.multipleTenants && !cliConnection && classifyAdminHost(returnHost).kind !== "slug";

  if (data.mfaRequired || data.emailOtpRequired) {
    // Only a pending cookie was minted (forwarded above); the code step
    // resumes from it, exactly as after a password sign-in.
    return toLogin({
      challenge: data.mfaRequired ? "mfa" : "email_otp",
      ...(pick ? { multi: "1" } : returnTo ? { returnUrl: returnTo } : {}),
    });
  }

  const destination = pick ? `${origin}/pick-tenant` : returnTo || `${origin}/`;
  return NextResponse.redirect(destination, { status: 303 });
}

function sameHost(url: string, host: string): boolean {
  try {
    const u = new URL(url);
    return u.protocol === "https:" && u.host === host;
  } catch {
    return false;
  }
}

function isCLIConnectionReturn(raw: string, origin: string): boolean {
  try {
    const url = new URL(raw);
    if (url.origin !== origin || url.pathname !== "/cli/login") return false;
    const fields = ["admin", "callback", "state", "key"] as const;
    if (fields.some((field) => url.searchParams.getAll(field).length !== 1))
      return false;
    parseCLIBrowserRequest(
      Object.fromEntries(
        fields.map((field) => [field, url.searchParams.get(field)]),
      ),
    );
    return true;
  } catch {
    return false;
  }
}
