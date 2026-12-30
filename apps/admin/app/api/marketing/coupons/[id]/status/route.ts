import { NextRequest, NextResponse } from "next/server";
import { getServerSessionContext } from "@/lib/auth/serverSession";
import { patchCoupon } from "@/lib/api/coupons-api";

// POST { enabled: boolean } — the API enforces the coupon edit role.
export async function POST(request: NextRequest, { params }: { params: Promise<{ id: string }> }) {
  const session = await getServerSessionContext();
  if (!session.currentStore) {
    return NextResponse.json({ message: "No store selected" }, { status: 400 });
  }
  const { id } = await params;
  const body = (await request.json().catch(() => null)) as { enabled?: unknown } | null;
  if (typeof body?.enabled !== "boolean") {
    return NextResponse.json({ message: "enabled must be true or false" }, { status: 400 });
  }
  const updated = await patchCoupon(
    session.currentStore.id,
    id,
    { status: body.enabled ? "active" : "disabled" },
    { userId: session.userId, tenantId: session.tenantId },
  );
  if (!updated) {
    return NextResponse.json({ message: "Couldn't change this code. Try again." }, { status: 502 });
  }
  return NextResponse.json({ ok: true });
}
