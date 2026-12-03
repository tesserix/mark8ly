import { NextResponse } from "next/server";

// Pages are prerendered at build time, so the analytics keys the Helm chart
// supplies at runtime can never be baked into their HTML. The browser reads
// them from here instead. Both are public browser keys, not secrets.
export const dynamic = "force-dynamic";

export function GET() {
  return NextResponse.json(
    {
      posthogKey: process.env.POSTHOG_KEY || null,
      posthogHost: process.env.POSTHOG_HOST || null,
    },
    { headers: { "Cache-Control": "no-store" } },
  );
}
