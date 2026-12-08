// RFC 8058 one-click unsubscribe target (List-Unsubscribe-Post). Mail providers
// POST here with the token in the query; the unsubscribe page posts JSON.
import { headers } from "next/headers";
import { resolveStoreSlug } from "@/lib/slug";
import { marketplaceStoreUrl, proxyJson } from "../checkout/_proxy";

export const dynamic = "force-dynamic";

export async function POST(req: Request): Promise<Response> {
  const slug = await resolveStoreSlug((await headers()).get("host"));
  if (!slug) return Response.json({ error: "missing_store" }, { status: 400 });
  let token = new URL(req.url).searchParams.get("t") ?? "";
  if (!token && req.headers.get("content-type")?.includes("application/json")) {
    token = String(((await req.json().catch(() => ({}))) as { token?: unknown }).token ?? "");
  }
  return proxyJson(`${marketplaceStoreUrl(slug)}/unsubscribe`, {
    method: "POST",
    body: JSON.stringify({ token }),
  });
}
