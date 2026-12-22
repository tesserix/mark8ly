import { headers } from "next/headers";
import { NextResponse } from "next/server";

import { refundReturn } from "@/lib/api/marketplace-api";

export async function POST(
  req: Request,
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
  const body = (await req.json().catch(() => ({}))) as { amount?: string; reason?: string };
  const amount = (body.amount ?? "").trim();
  if (!/^\d+(\.\d{1,2})?$/.test(amount) || Number(amount) <= 0) {
    return NextResponse.json(
      { error: "validation_failed", message: "Enter a refund amount greater than zero." },
      { status: 400 },
    );
  }
  const result = await refundReturn(storeId, id, amount, body.reason ?? "", { userId, tenantId, email });
  if (!result.ok) {
    return NextResponse.json(
      { error: result.error.code, message: result.error.message },
      { status: 400 },
    );
  }
  return NextResponse.json(result.data);
}
