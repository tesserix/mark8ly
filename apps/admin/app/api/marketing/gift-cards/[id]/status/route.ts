import { userMessage } from "@repo/ui/user-message";
import { NextRequest, NextResponse } from "next/server";
import { getServerSessionContext } from "@/lib/auth/serverSession";
import { setGiftCardEnabled } from "@/lib/api/marketplace-api";

// POST { enabled: boolean } — the API enforces the gift-card edit role.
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
  try {
    await setGiftCardEnabled(session.currentStore.id, id, body.enabled, {
      userId: session.userId,
      tenantId: session.tenantId,
    });
    return NextResponse.json({ ok: true });
  } catch (err: unknown) {
    return NextResponse.json({ message: userMessage(err) }, { status: 502 });
  }
}
