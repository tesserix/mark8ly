"use server";

import { configureShippitTracking } from "@/lib/api/settings-api";
import { headers } from "next/headers";
import { revalidatePath } from "next/cache";
import { z } from "zod";
import { resolveStoreId } from "@/lib/auth/serverSession";
import { submitShippitConnection } from "@/lib/api/shippit-api";

const inputSchema = z
  .object({
    warehouse_id: z.uuid(),
    api_key: z
      .string()
      .min(1)
      .max(4096)
      .refine((value) => /^[!-~]+$/.test(value)),
  })
  .strict();
export async function connectShippit(
  input: unknown,
): Promise<
  { ok: true; state: "verified" | "ready" } | { ok: false; message: string }
> {
  const h = await headers();
  const storeId = await resolveStoreId();
  const userId = h.get("x-session-user-id") ?? "";
  const tenantId = h.get("x-session-tenant-id") ?? "";
  if (!userId || !tenantId || !storeId)
    return { ok: false, message: "Session expired. Sign in again." };
  if (!isOwnerOrAdmin(h.get("x-session-role")))
    return { ok: false, message: "Only the store owner or an admin can connect Shippit." };
  const parsed = inputSchema.safeParse(input);
  if (!parsed.success)
    return {
      ok: false,
      message: "Choose a pickup warehouse and enter a valid API key.",
    };
  const result = await submitShippitConnection(storeId, parsed.data, {
    userId,
    tenantId,
  });
  if (result.ok) revalidatePath("/settings/shipping");
  return result;
}

export async function enableShippitTracking(): Promise<boolean> {
  const h = await headers();
  const storeId = await resolveStoreId();
  const userId = h.get("x-session-user-id");
  const tenantId = h.get("x-session-tenant-id");
  if (!storeId || !tenantId || !userId || !isOwnerOrAdmin(h.get("x-session-role")))
    return false;
  return configureShippitTracking(storeId, { tenantId, userId });
}

function isOwnerOrAdmin(role: string | null): boolean {
  return role === "owner" || role === "admin";
}
