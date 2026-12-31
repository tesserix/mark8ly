"use server";

// Ownership transfer (#1699) server actions. The uid comes from the
// session headers middleware set; platform-api decides who may act.

import { headers } from "next/headers";
import { revalidatePath } from "next/cache";
import { userMessage } from "@repo/ui/user-message";

import {
  PlatformApiError,
  type CoOwnerAction,
  cancelOwnershipTransfer,
  confirmCoOwnerChange,
  confirmOwnershipTransfer,
  startCoOwnerChange,
  startOwnershipTransfer,
} from "@/lib/api/platform-api";

export type TransferResult = { ok: true } | { ok: false; code: string; message: string };

async function session() {
  const h = await headers();
  return { tenantId: h.get("x-session-tenant-id") ?? "", uid: h.get("x-session-user-id") ?? "" };
}

async function run(fn: (tenantId: string, uid: string) => Promise<unknown>): Promise<TransferResult> {
  const { tenantId, uid } = await session();
  if (!tenantId || !uid) {
    return { ok: false, code: "no_session", message: "Your session has expired. Please sign in again." };
  }
  try {
    await fn(tenantId, uid);
    revalidatePath("/settings/team");
    return { ok: true };
  } catch (err) {
    if (err instanceof PlatformApiError) return { ok: false, code: err.code, message: err.message };
    return { ok: false, code: "unknown", message: userMessage(err) };
  }
}

export async function startTransfer(toEmail: string): Promise<TransferResult> {
  return run((t, u) => startOwnershipTransfer(t, u, toEmail.trim().toLowerCase()));
}

export async function confirmTransfer(code: string): Promise<TransferResult> {
  return run((t, u) => confirmOwnershipTransfer(t, u, code.trim()));
}

export async function cancelTransfer(): Promise<TransferResult> {
  return run((t, u) => cancelOwnershipTransfer(t, u));
}

export async function startCoOwner(action: CoOwnerAction, email: string): Promise<TransferResult> {
  return run((t, u) => startCoOwnerChange(t, u, action, email.trim().toLowerCase()));
}

export async function confirmCoOwner(code: string): Promise<TransferResult> {
  return run((t, u) => confirmCoOwnerChange(t, u, code.trim()));
}
