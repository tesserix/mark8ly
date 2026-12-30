"use server";

import { headers } from "next/headers";
import { revalidatePath } from "next/cache";
import { userMessage } from "@repo/ui/user-message";

import { PlatformApiError, acceptOwnershipTransfer } from "@/lib/api/platform-api";

export type AcceptTransferResult = { ok: true } | { ok: false; code: string; message: string };

/** Accepts ownership as the signed-in user; platform-api checks the token is theirs. */
export async function acceptTransfer(token: string): Promise<AcceptTransferResult> {
  const h = await headers();
  const tenantId = h.get("x-session-tenant-id") ?? "";
  const uid = h.get("x-session-user-id") ?? "";
  if (!tenantId || !uid) {
    return { ok: false, code: "no_session", message: "Your session has expired. Please sign in again." };
  }
  try {
    await acceptOwnershipTransfer(tenantId, uid, token);
    revalidatePath("/", "layout");
    return { ok: true };
  } catch (err) {
    if (err instanceof PlatformApiError) return { ok: false, code: err.code, message: err.message };
    return { ok: false, code: "unknown", message: userMessage(err) };
  }
}
