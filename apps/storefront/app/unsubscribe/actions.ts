"use server";

import { headers } from "next/headers";
import { resolveStoreSlug } from "@/lib/slug";
import { marketplaceStoreUrl, proxyJson } from "../api/checkout/_proxy";

/** Opts the recipient behind `token` out of this store's marketing email. */
export async function unsubscribe(token: string): Promise<{ ok: boolean }> {
  const slug = await resolveStoreSlug((await headers()).get("host"));
  if (!slug || !token) return { ok: false };
  const res = await proxyJson(`${marketplaceStoreUrl(slug)}/unsubscribe`, {
    method: "POST",
    body: JSON.stringify({ token }),
  });
  return { ok: res.ok };
}
