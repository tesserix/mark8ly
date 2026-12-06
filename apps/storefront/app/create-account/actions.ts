"use server";

// Server actions for storefront customer account creation.
//
// A real two-step sign-up, because an email/password account created
// against Zitadel starts life UNVERIFIED (see services/auth-bff's customer_handler.go).
// Why that verification step exists at all — and why it is not
// decorative — matters for the copy this file returns: the storefront's
// Google-through-Zitadel path (auth/idp/finish/route.ts) deliberately
// refuses to link a Google identity to an account whose email is
// unverified. Skip verification here and every shopper who later clicks
// "Continue with Google" would be permanently locked out of linking that
// address. So:
//
//   1. registerCustomer  -> POST /auth/customer/register (creates the
//      account, emails a 6-character code; the code itself never leaves
//      auth-bff — see lib/auth/auth-bff-customer.ts's
//      registerCustomerAccount doc).
//   2. The form shows a "check your email" step.
//   3. verifyCustomerEmail -> POST /auth/customer/verify-email (submits
//      the code) and, ONLY on success, mints the session via the shared
//      completeCustomerSignIn tail — the SAME function customerSignIn,
//      confirmCustomerTotp, and the Google idp/finish route all call.
//      There is exactly one cookie-minting path in this app; this file
//      does not add a second.
//
// Every export below is async — this is a `"use server"` module, and
// Next.js silently strips any non-async runtime export from one (see
// lib/auth/customer-sign-in-result.ts's file header for the full
// explanation of why that rule bit this repo before). The
// CreateAccountStep/CreateAccountFormState/RegisterCustomerResult types
// and the pure applyRegisterResult/applyVerifyResult state-transition
// functions the form uses accordingly live in
// @/lib/auth/create-account-flow, not here.

import {
  AuthBffCustomerError,
  registerCustomerAccount,
  verifyCustomerEmailCode,
} from "@/lib/auth/auth-bff-customer";
import { customerSignupErrorMessage } from "@/lib/auth/customer-signup-messages";
import type { RegisterCustomerResult } from "@/lib/auth/create-account-flow";
import { completeCustomerStoreJoin, resolveStore } from "@/lib/auth/customer-session";
import { normalizeCustomerEmail } from "@/lib/auth/normalize-customer-email";
import { currentStoreName } from "@/lib/auth/current-store-name";
import type { CustomerSignInResult as Result } from "@/lib/auth/customer-sign-in-result";
import { signPendingSignup, verifyPendingSignup } from "@/lib/auth/pending-signup-token";
import { headers } from "next/headers";
import { sanitizeHost } from "@/lib/host";

// Re-exported so callers that only import from this module (the form)
// don't also need to reach into lib/auth/create-account-flow for the
// result shape registerCustomer returns. `type` exports are erased at
// compile time and are exempt from the async-only rule above.
export type { RegisterCustomerResult };

interface RegisterCustomerInput {
  email: string;
  password: string;
}

/**
 * registerCustomer is step 1 of the sign-up flow: it creates the
 * (unverified) account and triggers auth-bff's verification email. It
 * mints no cookie under any outcome — there is nothing to mint a session
 * for until the address is verified.
 */
export async function registerCustomer(
  input: RegisterCustomerInput,
): Promise<RegisterCustomerResult> {
  try {
    // Normalize ONCE, before this address goes anywhere — to auth-bff, into
    // the signed token, or (later, via completeCustomerSignIn) into the
    // session cookie and marketplace-api's customer upsert. auth-bff
    // echoes req.Email back verbatim, so registerCustomerAccount's
    // response is expected to already equal this normalized value; it is
    // normalized again below anyway (idempotent — see
    // normalizeCustomerEmail's doc) rather than trusted to have stayed
    // that way, since the whole point is that this file, not auth-bff,
    // is the one making that guarantee.
    const email = normalizeCustomerEmail(input.email);
    const outcome = await registerCustomerAccount({
      email,
      password: input.password,
      storeName: await currentStoreName(),
    });
    if (outcome.kind === "created") {
      const normalizedEmail = normalizeCustomerEmail(outcome.email);
      // Sign {uid, email} together NOW, from the values THIS server just
      // got back from Zitadel — never from anything the client sends.
      // verifyCustomerEmail below refuses to proceed unless this exact
      // token comes back with an exactly matching {uid, email}. See
      // @/lib/auth/pending-signup-token's file header for the
      // account-takeover this closes.
      const token = signPendingSignup(outcome.uid, normalizedEmail);
      return { ok: true, uid: outcome.uid, email: normalizedEmail, token };
    }
    return {
      ok: false,
      code: outcome.code,
      message: customerSignupErrorMessage(outcome.code),
    };
  } catch (err) {
    if (err instanceof AuthBffCustomerError) {
      console.error("registerCustomer: auth-bff call failed", err.code);
    } else {
      console.error("registerCustomer: unexpected error", err);
    }
    return {
      ok: false,
      code: "zitadel_unavailable",
      message: customerSignupErrorMessage("zitadel_unavailable"),
    };
  }
}

interface VerifyCustomerEmailInput {
  uid: string;
  /**
   * The email registerCustomer's own response returned for this uid.
   *
   * SECURITY: this value is client-supplied and, on its own, UNTRUSTED —
   * POST /auth/customer/verify-email's 2xx body carries no email for this
   * function to check it against, so without `token` below an attacker
   * could register their own address (a genuine uid + code, delivered to
   * their own inbox — Zitadel's verify checks only {uid, code}, never
   * email) and then replay this call with a victim's email instead,
   * minting a session — and upserting a marketplace-api customer profile
   * — under the victim's identity with no interaction from the victim at
   * all. `token` is what stops that: see the check below and
   * @/lib/auth/pending-signup-token's file header.
   */
  email: string;
  /**
   * The HMAC token registerCustomer returned alongside {uid, email}
   * (@/lib/auth/pending-signup-token). Proves `email` above is exactly
   * what THIS server generated it for at register time, not a value the
   * client substituted afterwards.
   */
  token: string;
  /** The 6-character code the shopper read out of their verification
   *  email. Never logged — see verifyCustomerEmailCode's doc. */
  code: string;
  storeSlug: string;
}

/**
 * verifyCustomerEmail is step 2: it submits the code, and ONLY on a
 * verified outcome mints the session via completeCustomerSignIn — the
 * same tail every other sign-in path in this app shares. No cookie is
 * set on any failure branch below, including a wrong/expired code, a
 * tampered {uid, email, token} triple, an unresolvable host/store, or an
 * upstream failure.
 */
export async function verifyCustomerEmail(
  input: VerifyCustomerEmailInput,
): Promise<Result> {
  try {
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

    // Normalize the SAME way registerCustomer did before signing (see
    // normalizeCustomerEmail's doc) — a shopper who typed
    // "Shopper@Example.com" at register and has that exact string carried
    // through the form must still verify, and the normalized form is what
    // gets signed into the cookie / used as marketplace-api's upsert key
    // either way.
    const email = normalizeCustomerEmail(input.email);

    // Refuse BEFORE spending a Zitadel call or looking at the code at all:
    // if {uid, email} doesn't match what registerCustomer actually signed,
    // `email` cannot be trusted for anything downstream — completeCustomerSignIn
    // would otherwise mint a session under whatever address the caller
    // put here. Logged as a tamper signal, never with the code or token
    // value itself.
    if (!verifyPendingSignup(input.uid, email, input.token)) {
      console.error(
        "verifyCustomerEmail: rejected — {uid, email} did not match the signed pending-signup token",
      );
      return {
        ok: false,
        code: "invalid_request",
        message: customerSignupErrorMessage("invalid_request"),
      };
    }

    const outcome = await verifyCustomerEmailCode({ uid: input.uid, email, code: input.code });
    if (outcome.kind !== "verified") {
      return {
        ok: false,
        code: outcome.code,
        message: customerSignupErrorMessage(outcome.code),
      };
    }

    // Signing up at this store is the customer's explicit request to join
    // it, so the membership is created here rather than sending a brand-new
    // shopper to the "you don't have an account with this store" screen.
    // Joining is idempotent for an address that is already a member.
    return await completeCustomerStoreJoin(
      {
        uid: input.uid,
        email,
        store_slug: input.storeSlug,
        store_id: store.store_id,
        tenant_id: store.tenant_id,
      },
      cookieHost,
    );
  } catch (err) {
    if (err instanceof AuthBffCustomerError) {
      console.error("verifyCustomerEmail: auth-bff call failed", err.code);
    } else {
      console.error("verifyCustomerEmail: unexpected error", err);
    }
    return {
      ok: false,
      code: "zitadel_unavailable",
      message: customerSignupErrorMessage("zitadel_unavailable"),
    };
  }
}
