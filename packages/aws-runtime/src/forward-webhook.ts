// Public door for provider webhooks on AWS, where marketplace-api answers only signed calls.
// Forwards the untouched body and the provider's headers: signatures are verified upstream
// over the raw bytes.

// Never forwarded: hop-by-hop, the visitor's session, and anything the SigV4 signer sets.
const DROP = new Set([
  "connection", "keep-alive", "proxy-authenticate", "proxy-authorization", "te", "trailer",
  "transfer-encoding", "upgrade", "content-length", "host", "cookie", "authorization",
]);

export async function forwardWebhook(request: Request, url: string): Promise<Response> {
  const body = await request.arrayBuffer();
  const headers = new Headers();
  request.headers.forEach((value, key) => {
    const k = key.toLowerCase();
    if (!DROP.has(k) && !k.startsWith("x-amz-") && !k.startsWith("x-forwarded-")) headers.set(key, value);
  });

  let upstream: Response;
  try {
    upstream = await fetch(url, { method: "POST", headers, body, redirect: "manual", cache: "no-store" });
  } catch {
    // 502, not 200: the provider retries, and the event is not lost.
    return Response.json({ error: "bad_gateway" }, { status: 502 });
  }
  return new Response(await upstream.arrayBuffer(), {
    status: upstream.status,
    headers: { "Content-Type": upstream.headers.get("content-type") ?? "application/json" },
  });
}
