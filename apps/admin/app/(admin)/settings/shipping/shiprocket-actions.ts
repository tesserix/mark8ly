"use server";

import { headers } from "next/headers";
import { revalidatePath } from "next/cache";
import { z } from "zod";
import { resolveStoreId } from "@/lib/auth/serverSession";

const schema = z.union([
  z.strictObject({
    warehouse_id: z.uuid(),
    email: z.email().max(254),
    password: z.string().min(1).max(1024),
  }),
  z.strictObject({ warehouse_id: z.uuid() }),
]);

export async function connectShiprocket(input: unknown) {
  const h = await headers();
  const store = await resolveStoreId();
  const user = h.get("x-session-user-id");
  const tenant = h.get("x-session-tenant-id");
  const role = h.get("x-session-role");
  if (!user || !tenant || !store || (role !== "owner" && role !== "admin"))
    return "Sign in as the store owner or an admin to verify this account.";
  const parsed = schema.safeParse(input);
  if (!parsed.success)
    return "Choose a warehouse and enter both API credentials.";
  const unavailable =
    "Verification unavailable. Refresh settings before trying again.";
  try {
    const url = new URL(
      `/api/v1/admin/stores/${encodeURIComponent(store)}/settings/shipping/shiprocket/connect`,
      process.env.MARKETPLACE_API_URL,
    );
    if (url.protocol !== "https:" || url.username || url.password)
      return unavailable;
    const response = await fetch(url, {
      method: "POST",
      cache: "no-store",
      redirect: "error",
      signal: AbortSignal.timeout(28000),
      headers: {
        "Content-Type": "application/json",
        "X-User-Id": user,
        "X-Tenant-Id": tenant,
        ...(process.env.MARKETPLACE_INTERNAL_AUTH_SECRET
          ? { "X-Internal-Auth": process.env.MARKETPLACE_INTERNAL_AUTH_SECRET }
          : {}),
      },
      body: JSON.stringify(parsed.data),
    });
    if (response.status === 422)
      return "Check your API login and verified pickup address, including both address lines, city and PIN. No credentials changed.";
    if (!response.ok || (await response.json())?.data?.state !== "verified")
      return unavailable;
  } catch {
    return unavailable;
  }
  revalidatePath("/settings/shipping");
  return "Verified and saved securely. Checkout still uses simulation.";
}
