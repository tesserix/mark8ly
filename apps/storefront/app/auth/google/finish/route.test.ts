import { NextRequest } from "next/server";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/slug", () => ({ resolveStoreSlug: vi.fn() }));
vi.mock("@/lib/auth/customer-session", () => ({
  resolveStore: vi.fn(),
  completeCustomerSignIn: vi.fn(),
}));
vi.mock("@/lib/auth/auth-bff-customer", () => ({ redeemCognitoGoogle: vi.fn() }));

const cookieSet = vi.fn();
let cookieJar: Map<string, string>;
vi.mock("next/headers", () => ({
  cookies: async () => ({
    get: (name: string) => (cookieJar.has(name) ? { name, value: cookieJar.get(name) } : undefined),
    set: cookieSet,
  }),
}));

import { resolveStoreSlug } from "@/lib/slug";
import { completeCustomerSignIn, resolveStore } from "@/lib/auth/customer-session";
import { redeemCognitoGoogle } from "@/lib/auth/auth-bff-customer";
import { GET } from "./route";

const redeem = vi.mocked(redeemCognitoGoogle);
const complete = vi.mocked(completeCustomerSignIn);

const HOST = "bondi.dev.mark8ly.com";
const STORE = { tenant_id: "t1", store_id: "s1" };

function req(search: string, headers: Record<string, string> = {}): NextRequest {
  return new NextRequest(`https://${HOST}/auth/google/finish${search}`, {
    headers: { host: HOST, "x-forwarded-host": HOST, "x-forwarded-proto": "https", ...headers },
  });
}

function bindingCleared() {
  expect(cookieSet).toHaveBeenCalledWith(
    expect.objectContaining({ name: "m8_google_bind", value: "", maxAge: 0, path: "/", domain: ".dev.mark8ly.com" }),
  );
}

beforeEach(() => {
  vi.stubEnv("NEXT_PUBLIC_AUTH_PROVIDER", "cognito");
  vi.stubEnv("NEXT_PUBLIC_GOOGLE_SIGNIN", "true");
  vi.stubEnv("STOREFRONT_BASE_DOMAIN", "dev.mark8ly.com");
  cookieJar = new Map([["m8_google_bind", "bind-1"]]);
  vi.mocked(resolveStoreSlug).mockResolvedValue("bondi");
  vi.mocked(resolveStore).mockResolvedValue(STORE);
  complete.mockResolvedValue({ ok: true });
  redeem.mockResolvedValue({ kind: "complete", uid: "sub-1", email: "a@b.com" });
});

afterEach(() => {
  vi.unstubAllEnvs();
  vi.clearAllMocks();
});

describe("GET /auth/google/finish", () => {
  it("redeems with this host's slug, completes sign-in, and follows a same-store return_to", async () => {
    const back = encodeURIComponent(`https://${HOST}/account/security`);
    const res = await GET(req(`?code=hc1&return_to=${back}`));

    expect(redeem).toHaveBeenCalledWith({ handoffCode: "hc1", storeSlug: "bondi", binding: "bind-1" });
    expect(complete).toHaveBeenCalledWith(STORE, HOST, "bondi", { uid: "sub-1", email: "a@b.com" });
    expect(res.status).toBe(303);
    expect(res.headers.get("location")).toBe(`https://${HOST}/account/security`);
    bindingCleared();
  });

  it.each([
    "https://evil.example.com/account",
    `https://other.dev.mark8ly.com/account`,
    `http://${HOST}/account`,
    "/account/../x",
  ])("sends a foreign return_to (%s) to /account", async (rt) => {
    const res = await GET(req(`?code=hc1&return_to=${encodeURIComponent(rt)}`));
    expect(res.headers.get("location")).toBe(`https://${HOST}/account`);
  });

  it("sends a redeem error to /sign-in?error=invalid_code with no sign-in", async () => {
    redeem.mockResolvedValue({ kind: "failed", code: "invalid_code" });
    const res = await GET(req("?code=old"));
    expect(res.headers.get("location")).toBe(`https://${HOST}/sign-in?error=invalid_code`);
    expect(complete).not.toHaveBeenCalled();
    bindingCleared();
  });

  it("without the binding cookie is invalid_code without calling the backend", async () => {
    cookieJar.clear();
    const res = await GET(req("?code=hc1"));
    expect(res.headers.get("location")).toBe(`https://${HOST}/sign-in?error=invalid_code`);
    expect(redeem).not.toHaveBeenCalled();
    bindingCleared();
  });

  it("an unknown store is store_not_found", async () => {
    vi.mocked(resolveStore).mockResolvedValue(null);
    const res = await GET(req("?code=hc1"));
    expect(res.headers.get("location")).toBe(`https://${HOST}/sign-in?error=store_not_found`);
    expect(redeem).not.toHaveBeenCalled();
    bindingCleared();
  });

  it("an unusable host is invalid_host", async () => {
    const res = await GET(req("?code=hc1", { "x-forwarded-host": "10.0.0.1" }));
    expect(res.status).toBe(303);
    expect(res.headers.get("location")).toBe("/sign-in?error=invalid_host");
    expect(redeem).not.toHaveBeenCalled();
    bindingCleared();
  });

  it("any other completeCustomerSignIn failure is unavailable", async () => {
    complete.mockResolvedValue({ ok: false, code: "session_failed", message: "m" });
    const res = await GET(req("?code=hc1"));
    expect(res.headers.get("location")).toBe(`https://${HOST}/sign-in?error=unavailable`);
    bindingCleared();
  });

  it("uses x-forwarded-host over Host, and always https", async () => {
    const back = encodeURIComponent(`https://${HOST}/cart`);
    const res = await GET(
      req(`?code=hc1&return_to=${back}`, { host: "storefront.internal:3000", "x-forwarded-proto": "http" }),
    );
    expect(resolveStoreSlug).toHaveBeenCalledWith(HOST);
    expect(complete).toHaveBeenCalledWith(STORE, HOST, "bondi", { uid: "sub-1", email: "a@b.com" });
    expect(res.headers.get("location")).toBe(`https://${HOST}/cart`);
    complete.mockResolvedValue({ ok: false, code: "session_failed", message: "m" });
    const failed = await GET(req("?code=hc1", { "x-forwarded-proto": "http" }));
    expect(failed.headers.get("location")).toBe(`https://${HOST}/sign-in?error=unavailable`);
  });

  it("maps any other redeem failure or a throw to unavailable", async () => {
    redeem.mockResolvedValue({ kind: "failed", code: "http_502" });
    let res = await GET(req("?code=x"));
    expect(res.headers.get("location")).toBe(`https://${HOST}/sign-in?error=unavailable`);
    redeem.mockRejectedValue(new Error("down"));
    res = await GET(req("?code=x"));
    expect(res.headers.get("location")).toBe(`https://${HOST}/sign-in?error=unavailable`);
  });

  it("missing code is invalid_code without calling the backend", async () => {
    const res = await GET(req(""));
    expect(res.headers.get("location")).toBe(`https://${HOST}/sign-in?error=invalid_code`);
    expect(redeem).not.toHaveBeenCalled();
  });

  it("sends a verified non-member to /join, as the other finish route does", async () => {
    complete.mockResolvedValue({ ok: false, code: "membership_required", message: "m" });
    const res = await GET(req("?code=hc1"));
    expect(res.headers.get("location")).toBe(`https://${HOST}/join`);
  });

  it.each([
    ["flag off", "cognito", "false"],
    ["Zitadel stack", "", "true"],
  ])("404s when the Cognito Google flow is off (%s)", async (_n, provider, flag) => {
    vi.stubEnv("NEXT_PUBLIC_AUTH_PROVIDER", provider);
    vi.stubEnv("NEXT_PUBLIC_GOOGLE_SIGNIN", flag);
    const res = await GET(req("?code=hc1"));
    expect(res.status).toBe(404);
    expect(redeem).not.toHaveBeenCalled();
  });
});
