"use server";

import { cookies, headers } from "next/headers";
import { AuthBffError, googleLinkStart } from "@/lib/auth/auth-bff";
import { googleBindCookie } from "@/lib/auth/google-sign-in-admin";
import { classifyAdminHost } from "@/lib/auth/host-policy";
import { sanitizeReturnUrl } from "@/lib/auth/sanitize-return-url";
import { cognitoGoogleSignIn } from "@/lib/config";

export async function startGoogleOnlyAction(): Promise<
  | { ok: true; authUrl: string }
  | {
      ok: false;
      message: string;
      reauthenticationRequired?: boolean;
      reauthenticationUrl?: string;
    }
> {
  if (!cognitoGoogleSignIn)
    return { ok: false, message: "Google sign-in is not available." };
  const h = await headers();
  const host = h.get("x-forwarded-host") ?? h.get("host") ?? "";
  const returnTo = sanitizeReturnUrl(`https://${host}/settings/security`);
  if (!returnTo || classifyAdminHost(host).kind === "unknown")
    return {
      ok: false,
      message: "Open Security from your store dashboard and try again.",
    };
  try {
    const jar = await cookies();
    const cookieHeader = jar
      .getAll()
      .map((c) => `${c.name}=${c.value}`)
      .join("; ");
    const { authUrl, binding } = await googleLinkStart(cookieHeader, returnTo);
    jar.set(googleBindCookie(binding, 600));
    return { ok: true, authUrl };
  } catch (err) {
    if (
      err instanceof AuthBffError &&
      (err.code === "reauthentication_required" || err.code === "no_session")
    ) {
      return {
        ok: false,
        reauthenticationRequired: true,
        reauthenticationUrl: `/login?returnUrl=${encodeURIComponent(returnTo)}`,
        message:
          "Sign in again before changing your sign-in method, then return to Security.",
      };
    }
    return {
      ok: false,
      message:
        "Google is temporarily unavailable. Your sign-in method has not changed. Try again.",
    };
  }
}
