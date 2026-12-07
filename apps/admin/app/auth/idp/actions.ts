"use server";

// Server action that starts the admin app's "Continue with Google" flow.
// Called from SignInForm instead of it calling marketplace-api directly:
// AUTH_BFF_URL and MARKETPLACE_INTERNAL_AUTH_SECRET are server-only config
// (see @/lib/auth/auth-bff's file header) that must never reach the
// browser bundle.
//
// Every export of this module is async — Next.js strips any non-async
// runtime export from a "use server" module, so any future addition here
// must stay async or move to lib/.

import { cookies } from "next/headers";
import { AuthBffError, googleStart } from "@/lib/auth/auth-bff";
import { googleBindCookie } from "@/lib/auth/google-sign-in-admin";
import { sanitizeReturnUrl } from "@/lib/auth/sanitize-return-url";
import { cognitoGoogleSignIn } from "@/lib/config";

export type StartAdminGoogleSignInResult =
  | { ok: true; authUrl: string }
  | { ok: false; message: string };

/**
 * startCognitoGoogleSignIn is the Cognito-stack seller start: marketplace-api
 * seals the state and answers Google's auth URL plus a binding value, which
 * goes in the m8_google_bind cookie (10 minutes, the state's lifetime) for
 * app/auth/google/callback/route.ts to send back. marketplace-api validates
 * return_to again and falls back to the canonical admin host.
 */
export async function startCognitoGoogleSignIn(
  returnUrl?: string,
): Promise<StartAdminGoogleSignInResult> {
  if (!cognitoGoogleSignIn) return { ok: false, message: "Google sign-in is not available." };
  try {
    const { authUrl, binding } = await googleStart(sanitizeReturnUrl(returnUrl));
    (await cookies()).set(googleBindCookie(binding, 600));
    return { ok: true, authUrl };
  } catch (err) {
    console.error(
      "startCognitoGoogleSignIn: google start failed",
      err instanceof AuthBffError ? err.code : err,
    );
    return { ok: false, message: "Sign-in is unavailable right now. Try again shortly." };
  }
}
