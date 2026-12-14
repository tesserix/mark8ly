import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

// The Cognito-stack Google callback, through the real finishCognitoGoogleSignIn
// and auth-bff client with only fetch, next/headers and the tenant lookup mocked.

const flags = vi.hoisted(() => ({ on: true }));
vi.mock("@/lib/config", async () => {
  const actual = await vi.importActual<typeof import("@/lib/config")>("@/lib/config");
  return {
    ...actual,
    get cognitoGoogleSignIn() {
      return flags.on;
    },
  };
});

const cookieSet = vi.fn();
let cookieJar: Map<string, string>;
let headerMap: Map<string, string>;
vi.mock("next/headers", () => ({
  headers: async () => ({ get: (k: string) => headerMap.get(k.toLowerCase()) ?? null }),
  cookies: async () => ({
    get: (name: string) => (cookieJar.has(name) ? { name, value: cookieJar.get(name) } : undefined),
    set: cookieSet,
    getAll: () => [...cookieJar].map(([name,value])=>({name,value})),
  }),
}));

vi.mock("@/lib/api/platform-api", async () => {
  const actual = await vi.importActual<typeof import("@/lib/api/platform-api")>(
    "@/lib/api/platform-api",
  );
  return { ...actual, listMemberTenants: vi.fn() };
});

import { listMemberTenants } from "@/lib/api/platform-api";
import { GET } from "./route";

const listMemberTenantsMock = vi.mocked(listMemberTenants);
const fetchMock = vi.fn();
const HOST = "admin.dev.mark8ly.com";

function respond(status: number, body: unknown, setCookie?: string) {
  const headers = new Headers({ "Content-Type": "application/json" });
  if (setCookie) headers.append("Set-Cookie", setCookie);
  fetchMock.mockResolvedValue(new Response(JSON.stringify(body), { status, headers }));
}

function call(search = "?code=g-code&state=sealed") {
  return GET(
    new Request(`https://${HOST}/auth/google/callback${search}`, {
      headers: { host: HOST, "x-forwarded-proto": "https" },
    }),
  );
}

function location(res: Response) {
  return new URL(res.headers.get("location") ?? "");
}

function cookieNamed(name: string) {
  return cookieSet.mock.calls.map((c) => c[0]).filter((c) => c.name === name);
}

beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.stubEnv("MARKETPLACE_INTERNAL_AUTH_SECRET", "internal-secret");
  vi.stubEnv("SESSION_COOKIE_DOMAIN", ".dev.mark8ly.com");
  flags.on = true;
  cookieJar = new Map([["m8_google_bind", "bind-1"]]);
  headerMap = new Map([
    ["user-agent", "Mozilla/5.0 test-client"],
    ["x-forwarded-for", "198.51.100.7"],
    ["cloudfront-viewer-country", "AU"],
  ]);
  listMemberTenantsMock.mockResolvedValue([
    { tenant_id: "tenant-1", name: "The Bondi Store", role: "owner" },
  ]);
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
  vi.clearAllMocks();
});

describe("GET /auth/google/callback — seller", () => {
  it("sends code, state, binding and the device headers, forwards Set-Cookie and goes to return_to", async () => {
    respond(
      200,
      {
        data: {
          kind: "seller",
          uid: "u1",
          email: "s@example.com",
          tenant_id: "tenant-1",
          return_to: "https://bondi-admin.dev.mark8ly.com/orders",
        },
      },
      "m8_session=sess; Path=/; Domain=.dev.mark8ly.com; HttpOnly; Secure; Max-Age=3600",
    );

    const res = await call();

    expect(res.status).toBe(303);
    expect(res.headers.get("location")).toBe("https://bondi-admin.dev.mark8ly.com/orders");
    const [url, init] = fetchMock.mock.calls[0]!;
    expect(String(url)).toMatch(/\/auth\/google\/callback$/);
    expect(JSON.parse(init.body)).toEqual({ code: "g-code", state: "sealed", binding: "bind-1" });
    expect(init.headers).toMatchObject({
      "X-Internal-Auth": "internal-secret",
      "User-Agent": "Mozilla/5.0 test-client",
      "X-Forwarded-For": "198.51.100.7",
      "CloudFront-Viewer-Country": "AU",
    });
    expect(cookieNamed("m8_session")[0]).toMatchObject({
      value: "sess",
      domain: ".dev.mark8ly.com",
      httpOnly: true,
    });
    // Shared with the store's admin host this callback redirects to.
    expect(cookieNamed("m8_offer_passkey")[0]).toMatchObject({ value: "1", domain: ".dev.mark8ly.com", maxAge: 600 });
  });

  it("sends a multi-store account to /pick-tenant when return_to is the canonical host", async () => {
    listMemberTenantsMock.mockResolvedValue([
      { tenant_id: "tenant-1", name: "A", role: "owner" },
      { tenant_id: "tenant-2", name: "B", role: "staff" },
    ]);
    respond(200, {
      data: { kind: "seller", uid: "u1", tenant_id: "tenant-1", return_to: `https://${HOST}/` },
    });

    const res = await call();

    expect(res.headers.get("location")).toBe(`https://${HOST}/pick-tenant`);
  });

  it("an MFA step-up goes to the existing code step with only the pending cookie", async () => {
    respond(
      200,
      {
        data: {
          kind: "seller",
          uid: "u1",
          mfa_required: true,
          return_to: "https://bondi-admin.dev.mark8ly.com/",
        },
      },
      "m8_mfa_pending=p; Path=/; HttpOnly; Secure; Max-Age=300",
    );

    const res = await call();

    const loc = location(res);
    expect(loc.pathname).toBe("/login");
    expect(loc.searchParams.get("challenge")).toBe("mfa");
    expect(loc.searchParams.get("returnUrl")).toBe("https://bondi-admin.dev.mark8ly.com/");
    expect(loc.searchParams.has("authRequest")).toBe(false);
    expect(cookieNamed("m8_mfa_pending")).toHaveLength(1);
    expect(cookieNamed("m8_session")).toHaveLength(0);
    expect(cookieNamed("m8_offer_passkey")).toHaveLength(0);
  });

  it("an email-OTP step-up opens the email code step", async () => {
    respond(200, { data: { kind: "seller", uid: "u1", email_otp_required: true, return_to: "" } });

    const loc = location(await call());

    expect(loc.searchParams.get("challenge")).toBe("email_otp");
  });

  it.each([
    [401, "no_account"],
    [403, "account_disabled"],
    [400, "invalid_state"],
    [503, "unavailable"],
  ])("a %i %s goes back to admin /login with the code", async (status, code) => {
    respond(status, { error: code });

    const loc = location(await call());

    expect(loc.host).toBe(HOST);
    expect(loc.pathname).toBe("/login");
    expect(loc.searchParams.get("error")).toBe(code);
    expect(loc.searchParams.has("authRequest")).toBe(false);
  });
});

describe("GET /auth/google/callback — return_to defence in depth", () => {
  it("a seller return_to off the admin hosts falls back to the admin root", async () => {
    respond(200, {
      data: { kind: "seller", uid: "u1", tenant_id: "t", return_to: "https://evil.example/phish" },
    });
    const res = await call();
    expect(res.status).toBe(303);
    expect(location(res).host).toBe(HOST);
    expect(location(res).pathname).toBe("/");
  });

  it("a shopper return_to on another host is replaced by the store root", async () => {
    respond(200, {
      data: {
        kind: "shopper",
        store_slug: "bondi",
        return_to: "https://other.dev.mark8ly.com/account",
        handoff_code: "hc-1",
      },
    });
    const res = await call();
    expect(location(res).searchParams.get("return_to")).toBe("https://bondi.dev.mark8ly.com/");
  });
});

describe("GET /auth/google/callback — shopper", () => {
  it("hands the shopper to the store's finish route with the code and return_to", async () => {
    respond(200, {
      data: {
        kind: "shopper",
        store_slug: "bondi",
        return_to: "https://bondi.dev.mark8ly.com/products/a?x=1&y=2",
        handoff_code: "hc-1",
      },
    });

    const res = await call();

    expect(res.status).toBe(303);
    const loc = location(res);
    expect(loc.origin).toBe("https://bondi.dev.mark8ly.com");
    expect(loc.pathname).toBe("/auth/google/finish");
    expect(loc.searchParams.get("code")).toBe("hc-1");
    expect(loc.searchParams.get("return_to")).toBe("https://bondi.dev.mark8ly.com/products/a?x=1&y=2");
    // The store's finish route needs the binding cookie to redeem the code.
    expect(cookieSet).not.toHaveBeenCalled();
  });

  it("an error naming a store goes to that store's sign-in page", async () => {
    respond(401, { error: "google_failed", store_slug: "bondi" });

    const res = await call();

    expect(res.headers.get("location")).toBe("https://bondi.dev.mark8ly.com/sign-in?error=google_failed");
  });
});

describe("GET /auth/google/callback — refusals", () => {
  it("without the binding cookie answers invalid_state without calling marketplace-api", async () => {
    cookieJar.clear();

    const loc = location(await call());

    expect(loc.searchParams.get("error")).toBe("invalid_state");
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("Google's own error param goes to /login?error=google_failed", async () => {
    respond(401,{error:"google_failed"});
    const loc = location(await call("?error=access_denied&state=sealed"));

    expect(loc.pathname).toBe("/login");
    expect(loc.searchParams.get("error")).toBe("google_failed");
    expect(JSON.parse(fetchMock.mock.calls[0]![1].body)).toMatchObject({cancelled:true,state:"sealed"});
  });

  it.each([
    ["seller success", () => respond(200, { data: { kind: "seller", uid: "u1", tenant_id: "t", return_to: "" } })],
    [
      "seller step-up",
      () => respond(200, { data: { kind: "seller", uid: "u1", email_otp_required: true, return_to: "" } }),
    ],
    ["backend error", () => respond(401, { error: "no_account" })],
    ["store-named error", () => respond(401, { error: "google_failed", store_slug: "bondi" })],
    ["Google error param", () => respond(401,{error:"google_failed"}), "?error=access_denied&state=sealed"],
    ["missing binding", () => cookieJar.clear()],
  ])("clears the binding cookie on %s", async (_name, arrange, search?: string) => {
    arrange();

    await call(search);

    expect(cookieNamed("m8_google_bind")).toEqual([
      expect.objectContaining({ value: "", maxAge: 0, domain: ".dev.mark8ly.com", path: "/" }),
    ]);
  });

  it("404s when the Cognito Google flag is off", async () => {
    flags.on = false;

    const res = await call();

    expect(res.status).toBe(404);
    expect(fetchMock).not.toHaveBeenCalled();
  });
});

describe("Google CLI continuation", () => {
  it.each(["complete", "mfa", "email_otp"])(
    "preserves the CLI request for a multi-tenant account (%s)",
    async (challenge) => {
      listMemberTenantsMock.mockResolvedValue([
        { tenant_id: "tenant-1", name: "Wear Your Art", role: "owner" },
        { tenant_id: "tenant-2", name: "Another Store", role: "owner" },
      ]);
      const returnTo = `https://${HOST}/cli/login?${new URLSearchParams({ admin: "https://wear-your-art-admin.dev.mark8ly.com", callback: "http://127.0.0.1:12345/callback", state: "s".repeat(43), key: "k".repeat(392) })}`;
      respond(200, {
        data: {
          kind: "seller",
          uid: "u1",
          tenant_id: "tenant-1",
          return_to: returnTo,
          mfa_required: challenge === "mfa",
          email_otp_required: challenge === "email_otp",
        },
      });
      const loc = location(await call());
      if (challenge === "complete") expect(loc.href).toBe(returnTo);
      else {
        expect(loc.pathname).toBe("/login");
        expect(loc.searchParams.get("returnUrl")).toBe(returnTo);
        expect(loc.searchParams.get("challenge")).toBe(challenge);
      }
    },
  );
});

it("does not treat an invalid CLI callback as a valid connection continuation", async () => {
  listMemberTenantsMock.mockResolvedValue([
    { tenant_id: "tenant-1", name: "A", role: "owner" },
    { tenant_id: "tenant-2", name: "B", role: "staff" },
  ]);
  respond(200, {
    data: {
      kind: "seller",
      uid: "u1",
      tenant_id: "tenant-1",
      return_to: `https://${HOST}/cli/login?callback=https://attacker.example`,
    },
  });
  expect(location(await call()).pathname).toBe("/pick-tenant");
});

describe("Google-only conversion callback", () => {
  it("returns to the original Security page without replacing the current session", async () => {
    cookieJar.set("m8_session", "current-session");
    respond(200, {
      data: {
        kind: "linked",
        return_to: "https://bondi-admin.dev.mark8ly.com/settings/security",
      },
    });
    const res = await call();
    expect(res.headers.get("location")).toBe(
      "https://bondi-admin.dev.mark8ly.com/settings/security?google_linked=1",
    );
    expect(cookieNamed("m8_session")).toHaveLength(0);
    const [, init] = fetchMock.mock.calls[0]!;
    expect(init.headers.Cookie).toContain("m8_session=current-session");
    expect(listMemberTenantsMock).not.toHaveBeenCalled();
  });
  it("refuses a linked response with an external destination", async () => {
    respond(200, {
      data: {
        kind: "linked",
        return_to: "https://attacker.example/settings/security",
      },
    });
    const res = await call();
    expect(location(res).hostname).toBe(HOST);
    expect(location(res).searchParams.get("error")).toBe("invalid_state");
  });
});

it('returns an incomplete conversion to Security so cleanup can be retried',async()=>{
 respond(503,{error:'google_link_incomplete',link_return_to:'https://bondi-admin.dev.mark8ly.com/settings/security'});
 const res=await call();
 expect(res.headers.get('location')).toBe('https://bondi-admin.dev.mark8ly.com/settings/security?google_link_error=google_link_incomplete');
 expect(cookieNamed('m8_session')).toHaveLength(0);
});


it('returns a verified cancellation to Security without changing the session',async()=>{
 respond(200,{data:{kind:'link_cancelled',return_to:'https://bondi-admin.dev.mark8ly.com/settings/security'}});
 const res=await call('?error=access_denied&state=sealed');
 expect(res.headers.get('location')).toBe('https://bondi-admin.dev.mark8ly.com/settings/security?google_link_cancelled=1');
 expect(cookieNamed('m8_session')).toHaveLength(0);
 const [,init]=fetchMock.mock.calls[0]!;
 expect(JSON.parse(init.body)).toMatchObject({cancelled:true,state:'sealed',binding:'bind-1'});
});
