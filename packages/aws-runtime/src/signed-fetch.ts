import { AwsClient } from "aws4fetch";

// Edge-safe: Web Crypto and fetch only. The API function URLs are IAM-only. Requests from this server to those hosts
// are signed with the function's own role; every other request is untouched.
let original: typeof fetch | null = null;

// The function-URL front end rewrites or appends these before verifying the signature, so signing them yields a 403.
// They are still sent, just not covered by the signature.
const UNSIGNED = /^(x-forwarded-(for|proto|port|host)|forwarded|x-amzn-.*)$/;

export function installSignedFetch(hosts: string | undefined = process.env.API_SIGV4_HOSTS): void {
  if (original) return;
  const signed = new Set(
    (hosts ?? "")
      .split(",")
      .map((h) => h.trim().toLowerCase())
      .filter(Boolean),
  );
  if (signed.size === 0) return;
  const base = globalThis.fetch;
  original = base;
  console.info(`aws-runtime: signing requests to ${signed.size} API host(s)`);
  globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
    // Decide on the URL alone: building a Request would consume the body of a caller's
    // Request object, and unsigned calls must reach fetch exactly as they were made.
    const url = input instanceof Request ? input.url : String(input);
    if (!signed.has(new URL(url).hostname.toLowerCase())) return base(input, init);
    const req = new Request(input, init);
    // Credentials rotate with the Lambda's role, so read them per request.
    const aws = new AwsClient({
      accessKeyId: process.env.AWS_ACCESS_KEY_ID ?? "",
      secretAccessKey: process.env.AWS_SECRET_ACCESS_KEY ?? "",
      sessionToken: process.env.AWS_SESSION_TOKEN,
      service: "lambda",
      region: process.env.AWS_REGION,
    });
    // Hand aws4fetch plain url + init, never a Request: the runtime's Request objects can
    // carry an empty body stream even for GET, which aws4fetch then copies and Node rejects.
    const hasBody = req.method !== "GET" && req.method !== "HEAD";
    const body = hasBody ? await req.arrayBuffer() : undefined;
    const digest = await crypto.subtle.digest("SHA-256", body ?? new ArrayBuffer(0));
    const headers = new Headers(req.headers);
    headers.set("x-amz-content-sha256", Array.from(new Uint8Array(digest), (b) => b.toString(16).padStart(2, "0")).join(""));
    const unsigned = [...headers].filter(([name]) => UNSIGNED.test(name));
    for (const [name] of unsigned) headers.delete(name);
    const signedReq = await aws.sign(req.url, { method: req.method, headers, body });
    for (const [name, value] of unsigned) signedReq.headers.set(name, value);
    const res = await base(signedReq, { signal: req.signal, redirect: req.redirect, cache: req.cache });
    if (res.status === 401 || res.status === 403) {
      // AWS's refusal text says whether it was the signature or the permission; it holds no secret.
      const why = (await res.clone().text()).slice(0, 160);
      console.warn(`aws-runtime: ${req.method} ${new URL(req.url).pathname} refused with ${res.status}: ${why}`);
    }
    return res;
  }) as typeof fetch;
}

export function resetSignedFetchForTests(): void {
  if (original) globalThis.fetch = original;
  original = null;
}
