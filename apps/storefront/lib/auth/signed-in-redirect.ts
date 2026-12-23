import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { decodeSessionForScope } from "@/lib/session";

/** A same-site path to return to; anything that could leave the site becomes /account. */
export function safeNextPath(next: string | undefined): string {
  if (!next || !next.startsWith("/")) return "/account";
  if (next.startsWith("//") || next.includes("\\")) return "/account";
  return next;
}

/** Sign-in and sign-up pages are for signed-out shoppers: a signed-in one goes on to `next`. */
export async function redirectIfSignedIn(storeSlug: string | null | undefined, next = "/account"): Promise<void> {
  if (!storeSlug) return;
  const value = (await cookies()).get("mp_customer_session")?.value ?? "";
  if (decodeSessionForScope(value, { storeSlug })) redirect(safeNextPath(next));
}
