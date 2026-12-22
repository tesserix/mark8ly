import { headers } from "next/headers";
import { NextResponse } from "next/server";

import { markReturnReceived } from "@/lib/api/marketplace-api";

export async function POST(
  _req: Request,
  { params }: { params: Promise<{ storeId: string; id: string }> },
): Promise<Response> {
  const { storeId, id } = await params;
  const h = await headers();
  const userId = h.get("x-session-user-id") ?? "";
  const tenantId = h.get("x-session-tenant-id") ?? "";
  const email = h.get("x-session-email") ?? undefined;
  if (!userId || !tenantId) {
    return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  }
  const result = await markReturnReceived(storeId, id, { userId, tenantId, email });
  if (!result.ok) {
    return NextResponse.json(
      { error: result.error.code, message: result.error.message },
      { status: 400 },
    );
  }
  return NextResponse.json(result.data);
}
