// Public door for store payment webhooks (Stripe, Razorpay, PayPal) on AWS, where
// marketplace-api answers only signed calls. Forwards the untouched body and the
// provider's headers: signatures are verified upstream over the raw bytes.

const MARKETPLACE_API_URL = process.env.MARKETPLACE_API_URL || "http://localhost:8080";

// Never forwarded: hop-by-hop, the visitor's session, and anything the SigV4 signer sets.
const DROP = new Set([
  "connection", "keep-alive", "proxy-authenticate", "proxy-authorization", "te", "trailer",
  "transfer-encoding", "upgrade", "content-length", "host", "cookie", "authorization",
]);

export async function POST(
  request: Request,
  { params }: { params: Promise<{ storeSlug: string; provider: string }> },
): Promise<Response> {
  const { storeSlug, provider } = await params;
  const body = await request.arrayBuffer();
  const headers = new Headers();
  request.headers.forEach((value, key) => {
    const k = key.toLowerCase();
    if (!DROP.has(k) && !k.startsWith("x-amz-") && !k.startsWith("x-forwarded-")) headers.set(key, value);
  });

  let upstream: Response;
  try {
    upstream = await fetch(
      `${MARKETPLACE_API_URL}/api/v1/webhooks/${encodeURIComponent(storeSlug)}/${encodeURIComponent(provider)}`,
      { method: "POST", headers, body, redirect: "manual", cache: "no-store" },
    );
  } catch {
    // 502, not 200: the provider retries, and the event is not lost.
    return Response.json({ error: "bad_gateway" }, { status: 502 });
  }
  return new Response(await upstream.arrayBuffer(), {
    status: upstream.status,
    headers: { "Content-Type": upstream.headers.get("content-type") ?? "application/json" },
  });
}
