import { beforeEach, describe, expect, it, vi } from "vitest";

const session = vi.fn();
const events = vi.fn();
vi.mock("@/lib/auth/serverSession", () => ({ getServerSessionContext: () => session() }));
vi.mock("@/lib/api/support-chat", () => ({ events: (...a: unknown[]) => events(...a) }));

import { GET } from "@/app/api/support-chat/events/route";

const CHAT = "3f2a1c94-0000-4000-8000-0000000000aa";
const req = (qs: string, headers: Record<string, string> = {}) => {
  const r = new Request(`https://admin.example/api/support-chat/events?${qs}`, { headers }) as unknown as import("next/server").NextRequest;
  Object.defineProperty(r, "nextUrl", { value: new URL(r.url) });
  return r;
};

describe("GET /api/support-chat/events", () => {
  beforeEach(() => {
    session.mockReset().mockResolvedValue({ tenantId: "t-1", userId: "u-1" });
    events.mockReset().mockResolvedValue({ ok: true, data: { events: [], cursor: 12 } });
  });

  it("refuses anonymous callers without touching the platform", async () => {
    session.mockResolvedValue({ tenantId: "", userId: "" });
    expect((await GET(req(`chat=${CHAT}`))).status).toBe(401);
    expect(events).not.toHaveBeenCalled();
  });

  it("rejects a malformed chat id", async () => {
    expect((await GET(req("chat=../../x"))).status).toBe(400);
  });

  it("resumes from Last-Event-ID in preference to the query cursor", async () => {
    await GET(req(`chat=${CHAT}&after=3`, { "last-event-id": "41" }));
    expect(events).toHaveBeenCalledWith({ tenantId: "t-1", userId: "u-1" }, CHAT, 41, 20, expect.anything());
  });

  it("answers one SSE frame carrying the cursor as the event id", async () => {
    const res = await GET(req(`chat=${CHAT}`));
    expect(res.headers.get("content-type")).toContain("text/event-stream");
    const text = await res.text();
    expect(text).toContain("id: 12\n");
    expect(text).toContain("event: batch\n");
  });

  it("maps an unknown chat to 404 and an outage to 502", async () => {
    events.mockResolvedValue({ ok: false, status: 404, code: "NOT_FOUND" });
    expect((await GET(req(`chat=${CHAT}`))).status).toBe(404);
    events.mockResolvedValue({ ok: false, status: 500, code: "x" });
    expect((await GET(req(`chat=${CHAT}`))).status).toBe(502);
  });
});
