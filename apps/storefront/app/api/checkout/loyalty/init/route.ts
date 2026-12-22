import { cookies } from "next/headers";
import { decodeSessionForScope } from "@/lib/session";
import {
  marketplaceStoreUrl,
  proxyJson,
  requireStoreSlug,
} from "../../_proxy";

export const dynamic = "force-dynamic";

// GET /api/checkout/loyalty/init?store=:slug
//
// Returns the public loyalty program config and — for a signed-in, enrolled
// customer — their current balance. The balance is looked up by the session's
// email only: an email in the query string would let anyone read anyone's
// points and referral code. Used by the checkout page to surface the
// loyalty redemption toggle with real data. One combined call rather than
// two separate proxies to keep the client simple.
export async function GET(req: Request): Promise<Response> {
  const parsed = requireStoreSlug(req);
  if (parsed instanceof Response) return parsed;

  const cookieStore = await cookies();
  const session = decodeSessionForScope(cookieStore.get("mp_customer_session")?.value ?? "", {
    storeSlug: parsed.slug,
  });
  const email = session?.email?.trim() ?? "";

  const storeUrl = marketplaceStoreUrl(parsed.slug);

  const programPromise = proxyJson(`${storeUrl}/loyalty/program`);
  const customerPromise = email
    ? proxyJson(
        `${storeUrl}/loyalty/me?email=${encodeURIComponent(email)}`,
      )
    : Promise.resolve<Response | null>(null);

  const [programRes, customerRes] = await Promise.all([
    programPromise,
    customerPromise,
  ]);

  const programBody = await programRes
    .json()
    .catch(() => ({ data: null }));
  const customerBody = customerRes
    ? await customerRes.json().catch(() => ({ data: null }))
    : { data: null };

  return Response.json({
    program: programBody.data,
    customer: customerBody.data,
  });
}
