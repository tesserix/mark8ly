"use server";

// Passkey management for the signed-in user: the post-sign-in offer card and
// the Security page. Each call forwards the browser's session cookie to
// marketplace-api's /auth/passkeys routes, which scope everything to it.

import { cookies, headers } from "next/headers";
import type {
  PublicKeyCredentialCreationOptionsJSON,
  RegistrationResponseJSON,
} from "@simplewebauthn/browser";

import { AuthBffError, passkeyManage } from "@/lib/auth/auth-bff";
import { passkeyOfferCookie } from "@/lib/auth/passkey-offer";

export type Result<T> = { ok: true; data: T } | { ok: false; code: string; message: string };
export type PasskeySummary = { id: string; name: string; createdAt: string; lastUsedAt: string | null };

const MESSAGES: Record<string, string> = {
  reauthentication_required: "Sign in again to add a passkey.",
  no_session: "Sign in again to manage your passkeys.",
  not_allowed: "Passkeys aren't available for this account.",
  limit_reached: "You've reached the passkey limit. Remove one to add another.",
  already_registered: "You already have a passkey on this device.",
  challenge_expired: "That took too long. Try again.",
  not_found: "That passkey no longer exists.",
  invalid_name: "Use up to 60 letters, numbers or symbols for the name.",
};

function fail(err: unknown): { ok: false; code: string; message: string } {
  if (err instanceof AuthBffError) {
    return { ok: false, code: err.code, message: MESSAGES[err.code] ?? "Something went wrong. Please try again." };
  }
  console.error("passkey action failed with an unexpected error", err);
  return { ok: false, code: "unknown", message: "Something went wrong. Please try again." };
}

async function cookieHeader(): Promise<string> {
  return (await cookies()).getAll().map((c) => `${c.name}=${c.value}`).join("; ");
}

type Row = { id: string; name: string; created_at: string; last_used_at: string | null };

export async function listPasskeysAction(): Promise<Result<{ eligible: boolean; passkeys: PasskeySummary[] }>> {
  try {
    const data = await passkeyManage<{ eligible?: boolean; passkeys?: Row[] }>(await cookieHeader(), "GET", "");
    return {
      ok: true,
      data: {
        eligible: data?.eligible === true,
        passkeys: (data?.passkeys ?? []).map((p) => ({
          id: p.id,
          name: p.name,
          createdAt: p.created_at,
          lastUsedAt: p.last_used_at,
        })),
      },
    };
  } catch (err) {
    // The routes are unmounted when passkeys are off on this stage: hide the section, don't show an error.
    if (err instanceof AuthBffError && err.status === 404) return { ok: true, data: { eligible: false, passkeys: [] } };
    return fail(err);
  }
}

export async function beginPasskeyRegistration(): Promise<
  Result<{ challengeId: string; options: PublicKeyCredentialCreationOptionsJSON }>
> {
  try {
    const h = await headers();
    const host = h.get("x-forwarded-host") ?? h.get("host") ?? "";
    const origin = h.get("origin") ?? `https://${host}`;
    const data = await passkeyManage<{
      challenge_id?: unknown;
      options?: { publicKey?: PublicKeyCredentialCreationOptionsJSON };
    }>(await cookieHeader(), "POST", "/register/begin", { origin });
    // go-webauthn wraps the creation options as {publicKey: {...}}.
    const challengeId = data?.challenge_id;
    const options = data?.options?.publicKey;
    if (typeof challengeId !== "string" || !challengeId || !options) {
      throw new AuthBffError(502, "unrecognised_response_shape", "passkey register begin: no challenge_id/options");
    }
    return { ok: true, data: { challengeId, options } };
  } catch (err) {
    return fail(err);
  }
}

export async function finishPasskeyRegistration(input: {
  challengeId: string;
  credential: RegistrationResponseJSON;
}): Promise<Result<PasskeySummary>> {
  try {
    const data = await passkeyManage<{ id: string; name: string }>(await cookieHeader(), "POST", "/register/finish", {
      challenge_id: input.challengeId,
      credential: input.credential,
    });
    if (!data?.id) throw new AuthBffError(502, "unrecognised_response_shape", "passkey register finish: no id");
    // The finish answer is {id, name}; the passkey was created just now and not yet used.
    return { ok: true, data: { id: data.id, name: data.name, createdAt: new Date().toISOString(), lastUsedAt: null } };
  } catch (err) {
    return fail(err);
  }
}

export async function renamePasskeyAction(id: string, name: string): Promise<Result<null>> {
  try {
    await passkeyManage(await cookieHeader(), "PATCH", `/${encodeURIComponent(id)}`, { name });
    return { ok: true, data: null };
  } catch (err) {
    return fail(err);
  }
}

export async function removePasskeyAction(id: string): Promise<Result<null>> {
  try {
    await passkeyManage(await cookieHeader(), "DELETE", `/${encodeURIComponent(id)}`);
    return { ok: true, data: null };
  } catch (err) {
    return fail(err);
  }
}

/** Clears the one-shot offer cookie once the admin layout has read it. */
export async function clearPasskeyOffer(): Promise<void> {
  (await cookies()).set(passkeyOfferCookie(0));
}
