// Server-sent events for one chat. Each response holds until something happens (up to 20s), emits it as one
// frame, then ends; EventSource reconnects at once with Last-Event-ID, so nothing is missed and the route
// works whether or not the platform streams responses.

import { NextResponse, type NextRequest } from "next/server";

import { getServerSessionContext } from "@/lib/auth/serverSession";
import { events } from "@/lib/api/support-chat";

export const dynamic = "force-dynamic";

const UUID = /^[0-9a-fA-F-]{36}$/;

export async function GET(req: NextRequest) {
  const session = await getServerSessionContext();
  if (!session.tenantId || !session.userId) return NextResponse.json({ error: "unauthenticated" }, { status: 401 });
  const chatId = req.nextUrl.searchParams.get("chat") ?? "";
  if (!UUID.test(chatId)) return NextResponse.json({ error: "bad_chat" }, { status: 400 });

  const last = req.headers.get("last-event-id") ?? req.nextUrl.searchParams.get("after") ?? "-1";
  const after = Number.isSafeInteger(Number(last)) ? Number(last) : -1;

  const result = await events({ tenantId: session.tenantId, userId: session.userId }, chatId, after, 20, req.signal);
  if (!result.ok) {
    const status = result.status === 404 ? 404 : result.status === 501 ? 501 : 502;
    return NextResponse.json({ error: result.code }, { status });
  }
  const body = `retry: 300\nid: ${result.data.cursor}\nevent: batch\ndata: ${JSON.stringify(result.data)}\n\n`;
  return new Response(body, {
    headers: { "content-type": "text/event-stream; charset=utf-8", "cache-control": "no-store, no-transform", "x-accel-buffering": "no" },
  });
}
