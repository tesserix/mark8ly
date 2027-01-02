// Connect with Square OAuth callback. Square allows one redirect URL per app,
// so this lives on the canonical admin host (admin.<base>); the session cookie
// covers it. It finishes the connection for the store named in the signed
// state and sends the seller back to {slug}-admin.<base>/settings/payments.
//
// The state is read here only to route: marketplace-api verifies its
// signature, expiry, store and tenant before anything is saved.

import { headers } from "next/headers";

import { completeSquareConnect } from "@/lib/api/settings-api";

export const runtime = "nodejs";
export const dynamic = "force-dynamic";

const SLUG = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/;
// Reasons the payments page explains; anything else shows the generic failure.
const REASONS = new Set(["location_unusable", "account_in_use", "invalid_state"]);

function readState(state: string): { storeId: string; slug: string } | null {
  try {
    const payload = JSON.parse(Buffer.from(state.split(".")[0] ?? "", "base64url").toString("utf8")) as {
      s?: unknown;
      g?: unknown;
    };
    if (typeof payload.s !== "string" || typeof payload.g !== "string" || !SLUG.test(payload.g)) return null;
    return { storeId: payload.s, slug: payload.g };
  } catch {
    return null;
  }
}

export async function GET(req: Request): Promise<Response> {
  const url = new URL(req.url);
  const state = url.searchParams.get("state") ?? "";
  const target = readState(state);
  if (!target) return new Response("This Square link is not valid. Start again from Settings → Payments.", { status: 400 });

  // admin.<base> → {slug}-admin.<base>
  const base = url.host.replace(/^admin\./, "");
  const back = (outcome: "connected" | "failed", reason?: string) =>
    new Response(null, {
      status: 303,
      headers: {
        Location: `https://${target.slug}-admin.${base}/settings/payments?square=${outcome}${
          reason && REASONS.has(reason) ? `&reason=${reason}` : ""
        }`,
      },
    });

  const code = url.searchParams.get("code");
  if (!code || url.searchParams.get("error")) return back("failed");

  const h = await headers();
  const session = { userId: h.get("x-session-user-id") ?? "", tenantId: h.get("x-session-tenant-id") ?? "" };
  if (!session.userId || !session.tenantId) return back("failed");

  const result = await completeSquareConnect(target.storeId, code, state, session);
  return result.ok ? back("connected") : back("failed", result.error.code);
}
