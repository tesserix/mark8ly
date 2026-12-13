import { createHash } from "node:crypto";

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { installSignedFetch, resetSignedFetchForTests } from "./signed-fetch";

const API = "https://abc.lambda-url.ap-south-1.on.aws";
let seen: Request[];
let original: typeof fetch;

beforeEach(() => {
  seen = [];
  original = globalThis.fetch;
  globalThis.fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    seen.push(new Request(input, init));
    return new Response("ok");
  }) as typeof fetch;
  process.env.AWS_ACCESS_KEY_ID = "AKIDEXAMPLE";
  process.env.AWS_SECRET_ACCESS_KEY = "secret";
  process.env.AWS_SESSION_TOKEN = "session";
  process.env.AWS_REGION = "ap-south-1";
});

afterEach(() => {
  resetSignedFetchForTests();
  globalThis.fetch = original;
});

describe("installSignedFetch", () => {
  it("signs matching host", async () => {
    installSignedFetch("abc.lambda-url.ap-south-1.on.aws");
    await fetch(`${API}/internal/stores/by-slug/sugarcoat`);
    expect(seen[0]!.headers.get("authorization")).toMatch(/^AWS4-HMAC-SHA256 /);
    expect(seen[0]!.headers.get("x-amz-security-token")).toBe("session");
  });

  it("signs POST bodies", async () => {
    installSignedFetch("abc.lambda-url.ap-south-1.on.aws");
    const body = JSON.stringify({ a: 1 });
    await fetch(`${API}/api/v1/x`, { method: "POST", body, headers: { "content-type": "application/json" } });
    const want = createHash("sha256").update(body).digest("hex");
    expect(seen[0]!.headers.get("x-amz-content-sha256")).toBe(want);
    expect(await seen[0]!.text()).toBe(body);
  });

  it("keeps caller headers", async () => {
    installSignedFetch("abc.lambda-url.ap-south-1.on.aws");
    await fetch(`${API}/x`, { headers: { "X-Internal-Auth": "s3cret" } });
    expect(seen[0]!.headers.get("x-internal-auth")).toBe("s3cret");
  });

  it("signs GET requests passed as Request objects with an empty body", async () => {
    installSignedFetch("abc.lambda-url.ap-south-1.on.aws");
    // Next/OpenNext can hand fetch a GET Request carrying an empty body stream.
    const get = new Request(`${API}/platform/api/v1/x`, { method: "GET" });
    Object.defineProperty(get, "body", { value: new ReadableStream() });
    await fetch(get);
    expect(seen[0]!.method).toBe("GET");
    expect(seen[0]!.headers.get("authorization")).toMatch(/^AWS4-HMAC-SHA256 /);
  });

  it("leaves other hosts alone", async () => {
    installSignedFetch("abc.lambda-url.ap-south-1.on.aws");
    await fetch("https://api.stripe.com/v1/charges");
    expect(seen[0]!.headers.get("authorization")).toBeNull();
  });

  it("passes a POST Request to another host through with its body", async () => {
    installSignedFetch("abc.lambda-url.ap-south-1.on.aws");
    await fetch(new Request("https://api.stripe.com/v1/charges", { method: "POST", body: "amount=1" }));
    expect(await seen[0]!.text()).toBe("amount=1");
    expect(seen[0]!.headers.get("authorization")).toBeNull();
  });

  it("keeps the caller's abort signal on signed calls", async () => {
    installSignedFetch("abc.lambda-url.ap-south-1.on.aws");
    const ctl = new AbortController();
    await fetch(`${API}/x`, { signal: ctl.signal });
    ctl.abort();
    expect(seen[0]!.signal.aborted).toBe(true);
  });

  it("is idempotent", async () => {
    installSignedFetch("abc.lambda-url.ap-south-1.on.aws");
    installSignedFetch("abc.lambda-url.ap-south-1.on.aws");
    await fetch(`${API}/x`);
    expect(seen).toHaveLength(1);
    expect(seen[0]!.headers.get("authorization")).toMatch(/^AWS4-HMAC-SHA256 /);
  });

  it("does nothing without hosts", async () => {
    installSignedFetch("");
    await fetch(`${API}/x`);
    expect(seen[0]!.headers.get("authorization")).toBeNull();
  });

  it.each([
    ["x-forwarded-for", "203.0.113.9"],
    ["x-amzn-trace-id", "Root=1-abc"],
  ])("does not sign %s but still sends it", async (name, value) => {
    installSignedFetch("abc.lambda-url.ap-south-1.on.aws");
    await fetch(`${API}/auth/login`, { method: "POST", body: "{}", headers: { [name]: value, "x-internal-auth": "k" } });
    expect(seen[0]!.headers.get(name)).toBe(value);
    const signedHeaders = /SignedHeaders=([^,]+)/.exec(seen[0]!.headers.get("authorization") ?? "")?.[1]?.split(";");
    expect(signedHeaders).toContain("x-internal-auth");
    expect(signedHeaders).not.toContain(name);
  });
});

describe("signed fetch privacy",()=>{
 it("does not disclose private paths or refusal bodies in diagnostics",async()=>{
  const warn=vi.spyOn(console,"warn").mockImplementation(()=>{});
  globalThis.fetch=vi.fn(async()=>new Response('synthetic-private-person@example.invalid secret-token',{status:403})) as typeof fetch;
  try {
   installSignedFetch("abc.lambda-url.ap-south-1.on.aws");
   const response=await fetch(`${API}/auth/reset/synthetic-private-token`);
   expect(response.status).toBe(403);
   expect(await response.text()).toContain('synthetic-private-person@example.invalid');
   expect(JSON.stringify(warn.mock.calls)).not.toMatch(/synthetic-private|secret-token|example\.invalid/);
   expect(JSON.stringify(warn.mock.calls)).toContain('403');
  } finally {warn.mockRestore();}
 });
});
