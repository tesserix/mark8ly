// Shared decision logic behind the storefront's "Continue with Google"
// controls (CustomerSignInForm, CreateAccountForm). Lives under lib/**
// rather than inline in each component so it stays covered by
// apps/storefront's vitest config — components/** is not.
//
// resolveGoogleSignInUrl asks the startCustomerGoogleSignIn server action
// for Google's authUrl (marketplace-api /auth/google/start).

import { startCustomerGoogleSignIn } from "@/app/auth/idp/actions";
import type { GoogleSignInDest } from "@/lib/auth/google-sign-in-dest";

export type GoogleSignInIntent = "signin" | "signup" | "link";

export interface GoogleSignInArgs {
  storeSlug: string;
  intent: GoogleSignInIntent;
  dest: GoogleSignInDest;
  /** window.location.origin — passed in so this stays testable without a DOM. */
  origin: string;
}

export type ResolveGoogleSignInUrlResult =
  | { ok: true; url: string }
  | { ok: false; message: string };

/**
 * resolveGoogleSignInUrl mints the authUrl a "Continue with Google" click
 * should send the browser to. Returns a result instead of throwing so the
 * caller can render a truthful message rather than an unhandled rejection.
 *
 * `args.storeSlug` and `args.intent` are deliberately NOT passed on: the
 * store is resolved from the request's own host server-side (see
 * app/auth/idp/actions.ts), and sign-in and sign-up are the same Google
 * flow.
 */
export async function resolveGoogleSignInUrl(
  args: GoogleSignInArgs,
): Promise<ResolveGoogleSignInUrlResult> {
  const result = await startCustomerGoogleSignIn(args.dest);
  if (!result.ok) return result;
  return { ok: true, url: result.authUrl };
}
