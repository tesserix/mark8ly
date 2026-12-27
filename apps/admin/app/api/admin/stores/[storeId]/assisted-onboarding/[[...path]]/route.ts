// Same-origin proxy for assisted onboarding; only the allow-listed sub-paths reach marketplace-api.
import { headers } from "next/headers";
import { NextResponse } from "next/server";

import { isAllowedProxyCall } from "@/lib/assistedOnboarding";
import { commonHeaders } from "@/lib/api/marketplace-api";

const BASE = process.env.MARKETPLACE_API_URL ?? "http://localhost:8088";
const UUID_RE = /^[0-9a-fA-F-]{36}$/;

type Ctx = { params: Promise<{ storeId: string; path?: string[] }> };

async function forward(request: Request, { params }: Ctx): Promise<Response> {
  const { storeId, path } = await params;
  const method = request.method;
  if (!UUID_RE.test(storeId) || !isAllowedProxyCall(method, path)) {
    return NextResponse.json({ error: "not_found" }, { status: 404 });
  }
  const h = await headers();
  const userId = h.get("x-session-user-id") ?? "";
  const tenantId = h.get("x-session-tenant-id") ?? "";
  if (!userId || !tenantId) {
    return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  }
  const suffix = path && path.length > 0 ? `/${path.join("/")}` : "";
  const res = await fetch(`${BASE}/api/v1/admin/stores/${storeId}/assisted-onboarding${suffix}`, {
    method,
    cache: "no-store",
    headers: commonHeaders({ userId, tenantId, email: h.get("x-session-email") ?? undefined }),
    body: method === "POST" || method === "PUT" ? await request.text() : undefined,
  });
  if (res.status === 204) return new Response(null, { status: 204 });
  const body = await res.text();
  const out: Record<string, string> = { "Content-Type": "application/json" };
  const retryAfter = res.headers.get("Retry-After");
  if (retryAfter) out["Retry-After"] = retryAfter;
  return new Response(body, { status: res.status, headers: out });
}

export const GET = forward;
export const POST = forward;
export const PUT = forward;
export const DELETE = forward;
