"use server";

// Server action for storefront customer sign-in.
//
// Customer auth skips the merchant login entirely — it checks tenant
// membership, which customers don't have. Instead we:
//   1. Verify the credential — the login name + password go to
//      marketplace-api's storefront-customer endpoint (see
//      @/lib/auth/auth-bff-customer).
//   2. Set an HMAC-signed `mp_customer_session` cookie.
//   3. Ensure the customer profile exists in marketplace-api.

import { headers } from "next/headers";
import { verifyCustomerCredential } from "@/lib/auth/auth-bff-customer";
import { sanitizeHost } from "@/lib/host";
import { completeCustomerSignIn, resolveStore } from "@/lib/auth/customer-session";
import type { CustomerSignInResult as Result } from "@/lib/auth/customer-sign-in-result";

// `Result` (aliased above from `CustomerSignInResult`) lives in
// @/lib/auth/customer-sign-in-result — see that module's header for why
// shared shapes stay out of this `"use server"` file.

interface CustomerSignInInput {
  storeSlug: string;
  /** Deprecated: ignored. The trusted UID comes from the verified credential. */
  uid?: string;
  /** Deprecated: ignored. The trusted email comes from the verified credential. */
  email?: string;
  /** The login name (email) collected by the form. */
  loginName?: string;
  /** The password collected by the form. Never logged. */
  password?: string;
}

/**
 * handleSignInError maps a thrown error to the shared, user-facing
 * `Result` shape, so the sign-in path can never leak an internal error string (e.g.
 * AuthBffCustomerError's `.message`, which is literally
 * "auth-bff customer endpoint error: <code> (status <n>)") to the
 * shopper. The detail is logged server-side only.
 */
function handleSignInError(err: unknown, logLabel: string): Result {
  console.error(logLabel, err);
  return {
    ok: false,
    code: "unknown",
    message: "Sign-in is temporarily unavailable. Please try again shortly.",
  };
}

export async function customerSignIn(
  input: CustomerSignInInput,
): Promise<Result> {
  try {
    // Resolve and validate the customer-facing host first — it gates
    // the cookie Domain, so an invalid host means we cannot complete
    // sign-in regardless of token validity.
    const h = await headers();
    const rawHost = h.get("x-forwarded-host") ?? h.get("host");
    const cookieHost = sanitizeHost(rawHost);
    if (!cookieHost) {
      return {
        ok: false,
        code: "invalid_host",
        message: "Could not validate the host for sign-in. Please try again.",
      };
    }

    const store = await resolveStore(input.storeSlug);
    if (!store) {
      return {
        ok: false,
        code: "store_not_found",
        message: "Could not resolve this store. Please try again.",
      };
    }

    // Verify the credential and derive {uid, email}. Everything below —
    // cookie minting, domain scoping, profile/loyalty side effects — is
    // independent of how it was verified.
    let verified: { uid: string; email: string };
    {
      if (!input.loginName || !input.password) {
        return {
          ok: false,
          code: "invalid_request",
          message: "Email and password are required.",
        };
      }
      const outcome = await verifyCustomerCredential({
        loginName: input.loginName,
        password: input.password,
      });
      // Each non-"complete" outcome gets its own truthful message. No
      // cookie is set for any outcome below.
      switch (outcome.kind) {
        case "complete":
          verified = { uid: outcome.uid, email: outcome.email };
          break;
        case "rejected":
          // The one case this message IS true for: a wrong password or an
          // unknown login name, collapsed to a single outcome upstream
          // (see auth-bff-customer.ts) so this response can't be used to
          // enumerate accounts.
          return {
            ok: false,
            code: "invalid_credentials",
            message: "Email or password is incorrect.",
          };
        case "email_not_verified":
          // The password was CORRECT — marketplace-api only returns this
          // after Cognito checked it (see auth-bff-customer.ts's
          // parseCustomerOutcome) — but the account was registered and
          // never had its email confirmed. Telling this shopper
          // "Email or password is incorrect" would be false and send them
          // into a retry loop that can never succeed: no amount of
          // password resets fixes an unverified email, and this endpoint
          // never sends a new code on its own. Their only real recovery is
          // re-running create-account, which deletes and recreates the
          // unverified registration with a fresh code — so point them
          // there explicitly instead of leaving them stuck.
          return {
            ok: false,
            code: "email_not_verified",
            message:
              "This email address hasn't been verified yet. Go to Create account to get a new verification code.",
          };
      }
    }

    return await completeCustomerSignIn(store, cookieHost, input.storeSlug, verified);
  } catch (err) {
    return handleSignInError(err, "customerSignIn failed with an unexpected error");
  }
}
