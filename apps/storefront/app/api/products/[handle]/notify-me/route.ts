// POST /api/products/[handle]/notify-me — "Notify me when it's back" (F59).
// Guests may sign up; a signed-in shopper's session cookie is forwarded so
// marketplace-api can attach the signup to their account.

import { cookies, headers } from "next/headers";
import { resolveStoreSlug } from "@/lib/slug";
import { marketplaceStoreUrl, proxyJson, shopperIpHeader } from "../../../checkout/_proxy";

export const dynamic = "force-dynamic";

export async function POST(
  req: Request,
  { params }: { params: Promise<{ handle: string }> },
): Promise<Response> {
  const { handle } = await params;
  const h = await headers();
  const slug = await resolveStoreSlug(h.get("host"));
  if (!slug) {
    return Response.json(
      { error: "missing_store", message: "Could not resolve store slug" },
      { status: 400 },
    );
  }
  const session = (await cookies()).get("mp_customer_session")?.value;
  return proxyJson(
    `${marketplaceStoreUrl(slug)}/products/${encodeURIComponent(handle)}/notify-me`,
    {
      method: "POST",
      headers: { ...shopperIpHeader(h), ...(session ? { Cookie: `mp_customer_session=${session}` } : {}) },
      body: await req.text(),
    },
  );
}
