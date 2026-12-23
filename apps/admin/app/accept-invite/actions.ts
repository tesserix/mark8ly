"use server";

import { userMessage } from "@repo/ui/user-message";
// Phase P — accept-invite server action.
//
// The invitee chooses a password on AcceptInviteForm; platform-api's
// accept endpoint creates the account in Cognito, writes the role, marks the invitation accepted and returns the
// tenant_id. The invitee is then sent to sign in.
//
// Errors map to a discriminated-union result the client surfaces inline.

import { headers } from "next/headers";

import {
  acceptInvitation,
  PlatformApiError,
} from "@/lib/api/platform-api";
import { AuthBffError } from "@/lib/auth/auth-bff";
import { slugAdminHost } from "@/lib/auth/mark8ly-host";
import { validateNewPassword } from "@/lib/auth/password-policy";

/**
 * The message shown when platform-api could not finish provisioning the
 * invitee (the Cognito user or the role).
 *
 * Only used when platform-api sent no message of its own. Its message is
 * preferred because it is written against the failure that actually
 * happened; this is the floor, not the ceiling. What must never happen
 * is `provisioning_failed` collapsing into "Something went wrong" —
 * a half-provisioned teammate is invisible until they try to sign in,
 * and the invitation is still pending, so "open the link again" is
 * genuinely the fix.
 */
const PROVISIONING_FAILED_FALLBACK =
  "We couldn't finish setting up your account. Your invite is still valid — open the invitation link again to retry, and contact the person who invited you if it keeps failing.";

export interface AcceptInviteInput {
  token: string;
  /** The invitation's email. Normalised to lowercase before it leaves
   *  this action, so a `Staff@Example.com` sent verbatim cannot miss its
   *  own lowercased membership later. */
  email: string;
  password: string;
  /** The invitation's store slug, used only to build the sign-in target. */
  tenantSlug: string;
}

/**
 * Where the invitee is sent once the accept succeeded: their store's admin, which
 * sends an unauthenticated visitor to the canonical sign-in form with a
 * valid returnUrl. A bare canonical /login would 404 (see middleware).
 */
async function cognitoSignInUrl(tenantSlug: string): Promise<string> {
  const h = await headers();
  const host = (h.get("x-forwarded-host") ?? h.get("host") ?? "").split(":")[0]!.toLowerCase();
  return `https://${slugAdminHost(host, tenantSlug)}/dashboard`;
}

export type AcceptInviteResult =
  | { ok: true; tenantId: string; signInUrl: string }
  | { ok: false; code: string; message: string };

function fail(err: unknown): {
  ok: false;
  code: string;
  message: string;
} {
  if (err instanceof PlatformApiError || err instanceof AuthBffError) {
    if (err.code === "provisioning_failed") {
      // `HTTP 500` is what PlatformApiError synthesizes when the
      // response carried no `message` — it is a stand-in for the
      // absence of one, not copy, and must not reach the invitee.
      const supplied = err.message?.trim() ?? "";
      const usable = supplied && !/^HTTP \d+$/.test(supplied);
      return {
        ok: false,
        code: err.code,
        message: usable ? supplied : PROVISIONING_FAILED_FALLBACK,
      };
    }
    return { ok: false, code: err.code, message: err.message };
  }
  return {
    ok: false,
    code: "unknown",
    message: userMessage(err),
  };
}

/**
 * acceptInvite. Two things it deliberately does NOT do:
 *
 *   1. No `uid`. The invitee has no provider account at this point, so
 *      there is no id to send; platform-api's Accept no longer requires
 *      one when a provisioner is wired.
 *   2. No session mint. The invitee is sent to sign in instead (see
 *      cognitoSignInUrl).
 */
export async function acceptInvite(
  input: AcceptInviteInput,
): Promise<AcceptInviteResult> {
  // Cognito would refuse a weak password mid-provisioning; say so first.
  const policyError = validateNewPassword(input.password);
  if (policyError) {
    return { ok: false, code: "password_policy", message: policyError };
  }
  try {
    const accepted = await acceptInvitation({
      token: input.token,
      verified_email: input.email.trim().toLowerCase(),
      password: input.password,
    });
    return {
      ok: true,
      tenantId: accepted.tenant_id,
      signInUrl: await cognitoSignInUrl(input.tenantSlug),
    };
  } catch (err) {
    return fail(err);
  }
}
