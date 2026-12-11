// Public door for the merchant app on AWS. The app calls https://api.<base>/api/v1/mobile/...;
// marketplace-api's function URL is IAM-only, so this server forwards each call signed with its
// own role (installSignedFetch). SigV4 needs the Authorization header, so the app's bearer token
// travels in X-Mobile-Authorization instead, which marketplace-api's BearerAuth reads.

// Never forwarded: hop-by-hop, cookies (the app has none; a browser's must not ride along), and
// anything the signer or the function URL front end sets.
const DROP = new Set([
  "connection", "keep-alive", "proxy-authenticate", "proxy-authorization", "te", "trailer",
  "transfer-encoding", "upgrade", "content-length", "host", "cookie", "authorization",
  "x-mobile-authorization",
]);

// Passed back to the app. Location matters for download routes that redirect to a presigned URL.
const RETURN = ["content-type", "cache-control", "location", "retry-after", "content-disposition"];

export async function forwardMobileApi(request: Request, base: string, path: string[]): Promise<Response> {
  // fetch would resolve a dot segment and step outside /api/v1/mobile (e.g. onto /internal).
  if (path.length === 0 || path.some((p) => p === "" || p === "." || p === "..")) {
    return Response.json({ error: "not_found" }, { status: 404 });
  }
  const incoming = new URL(request.url);
  const url = `${base.replace(/\/$/, "")}/api/v1/mobile/${path.map(encodeURIComponent).join("/")}${incoming.search}`;

  const headers = new Headers();
  request.headers.forEach((value, key) => {
    const k = key.toLowerCase();
    if (!DROP.has(k) && !k.startsWith("x-amz-") && !k.startsWith("x-forwarded-")) headers.set(key, value);
  });
  const bearer = request.headers.get("authorization");
  if (bearer) headers.set("X-Mobile-Authorization", bearer);
  // The per-IP sign-in limit needs the phone's address, not this server's. Same source the web
  // admin's sign-in forwards (apps/admin/app/login/actions.ts).
  const forwardedFor = request.headers.get("x-forwarded-for");
  if (forwardedFor) headers.set("X-Forwarded-For", forwardedFor);

  const hasBody = request.method !== "GET" && request.method !== "HEAD";
  let upstream: Response;
  try {
    upstream = await fetch(url, {
      method: request.method,
      headers,
      body: hasBody ? await request.arrayBuffer() : undefined,
      redirect: "manual",
      cache: "no-store",
    });
  } catch {
    return Response.json({ error: "bad_gateway", message: "Service temporarily unavailable." }, { status: 502 });
  }
  const out = new Headers();
  for (const name of RETURN) {
    const v = upstream.headers.get(name);
    if (v) out.set(name, v);
  }
  return new Response(upstream.status === 204 ? null : upstream.body, { status: upstream.status, headers: out });
}
