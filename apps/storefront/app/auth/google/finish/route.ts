// Cognito stack: where the admin app's Google callback hands a shopper
// back to their store (apps/admin/app/auth/google/callback/route.ts):
//   https://<slug>.<base>/auth/google/finish?code=<handoff>&return_to=<url>
//
// The handoff code is single-use and lives 30 s; marketplace-api refuses
// it for any store but the one it was minted for, so it is redeemed with
// the slug THIS host resolves to, and for any browser but the one that
// started the login, so it is redeemed with this browser's m8_google_bind
// cookie (cleared here on every branch). The session is minted by the same
// completeCustomerSignIn tail password sign-in uses (membership/join,
// loyalty). return_to is followed only when it is this very host.

import { cookies } from "next/headers";
import { NextResponse } from "next/server";
import { resolveStoreSlug } from "@/lib/slug";
import { sanitizeHost } from "@/lib/host";
import { completeCustomerSignIn, resolveStore } from "@/lib/auth/customer-session";
import { redeemCognitoGoogle } from "@/lib/auth/auth-bff-customer";
import { cognitoGoogleSignIn } from "@/lib/auth/auth-provider";

export const runtime = "nodejs";
export const dynamic = "force-dynamic";

export async function GET(req: Request): Promise<Response> {
  if (!cognitoGoogleSignIn()) return new NextResponse(null, { status: 404 });

  const jar = await cookies();
  const binding = jar.get("m8_google_bind")?.value ?? "";
  jar.set({
    name: "m8_google_bind",
    value: "",
    domain: `.${process.env.STOREFRONT_BASE_DOMAIN ?? ""}`,
    path: "/",
    httpOnly: true,
    secure: true,
    sameSite: "lax",
    maxAge: 0,
  });

  const url = new URL(req.url);
  const code = url.searchParams.get("code");
  const forwardedHost = req.headers.get("x-forwarded-host") ?? req.headers.get("host") ?? "";
  const cookieHost = sanitizeHost(forwardedHost);
  // Only a validated host goes into a redirect; without one, a relative Location.
  const origin = cookieHost ? `https://${cookieHost}` : "";
  const fail = (c: string) =>
    new Response(null, {
      status: 303,
      headers: { location: `${origin}/sign-in?error=${encodeURIComponent(c)}` },
    });

  if (!code || !binding) return fail("invalid_code");
  if (!cookieHost) return fail("invalid_host");
  const storeSlug = await resolveStoreSlug(cookieHost);
  const store = await resolveStore(storeSlug);
  if (!store) return fail("store_not_found");

  let outcome;
  try {
    outcome = await redeemCognitoGoogle({ handoffCode: code, storeSlug, binding });
  } catch {
    outcome = { kind: "failed" as const, code: "unavailable" };
  }
  if (outcome.kind !== "complete") {
    console.error("google finish: redeem rejected", outcome.code);
    return fail(outcome.code === "invalid_code" ? "invalid_code" : "unavailable");
  }

  const result = await completeCustomerSignIn(store, cookieHost, storeSlug, {
    uid: outcome.uid,
    email: outcome.email,
  });
  if (!result.ok) {
    // Same as the Zitadel finish: a verified shopper with no account here
    // gets the join screen (completeCustomerSignIn set the join grant).
    if (result.code === "membership_required") {
      return NextResponse.redirect(`${origin}/join`, { status: 303 });
    }
    console.error("google finish: completeCustomerSignIn failed", result.code);
    return fail("unavailable");
  }

  return NextResponse.redirect(sameHostOr(url.searchParams.get("return_to"), cookieHost, `${origin}/account`), {
    status: 303,
  });
}

function sameHostOr(returnTo: string | null, host: string, fallback: string): string {
  try {
    const u = new URL(returnTo ?? "");
    if (u.protocol === "https:" && u.host === host && !u.username && !u.password) return u.toString();
  } catch {
    // not a URL
  }
  return fallback;
}
