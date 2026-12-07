// apps/storefront/app/api/account/providers/route.ts
//
// Returns the linked sign-in providers for the current customer, read from
// the storefront-side mp_customer_session HMAC cookie. Cognito shoppers
// sign in with a password, so the answer is always that one provider; the
// response shape is what app/account/security/SecurityClient.tsx reads.

import { cookies, headers } from "next/headers";
import { NextResponse } from "next/server";
import { decodeSessionForScope } from "@/lib/session";
import { resolveStoreSlug } from "@/lib/slug";

export const runtime = "nodejs";
export const dynamic = "force-dynamic";

// Read at call time, not module scope, so a test's stubbed env is seen.
function internalSecret(): string {
  return process.env.MARKETPLACE_INTERNAL_AUTH_SECRET ?? "";
}

export async function GET(): Promise<Response> {
  const secret = internalSecret();
  if (!secret) {
    return NextResponse.json(
      { error: "providers_not_configured" },
      { status: 503 },
    );
  }

  const c = await cookies();
  const sessionCookie = c.get("mp_customer_session")?.value;
  if (!sessionCookie) {
    return NextResponse.json({ error: "no_session" }, { status: 401 });
  }

  const h = await headers();
  const storeSlug = await resolveStoreSlug(h.get("host"));
  const session = decodeSessionForScope(sessionCookie, { storeSlug });
  if (!session) {
    return NextResponse.json({ error: "invalid_session" }, { status: 401 });
  }

  return NextResponse.json({
    data: { providers: [{ provider_id: "password", email: session.email }] },
  });
}
