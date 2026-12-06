import { headers } from "next/headers";
import { fetchStoreBySlug } from "@/lib/api/platform-api";
import { resolveStoreSlug } from "@/lib/slug";

/**
 * The display name of the store this request's host serves, for the branded
 * Cognito code emails. Looked up server-side so a client cannot put words in
 * our email. Best effort: undefined means the generic mark8ly copy.
 */
export async function currentStoreName(): Promise<string | undefined> {
  try {
    const slug = await resolveStoreSlug((await headers()).get("host"));
    return (await fetchStoreBySlug(slug))?.name || undefined;
  } catch {
    return undefined;
  }
}
