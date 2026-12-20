import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { chatEnabled, current, send } from "@/lib/api/support-chat";

const who = { tenantId: "t-1", userId: "u-1" };

describe("support chat client", () => {
  beforeEach(() => vi.stubEnv("TESSERIX_SUPPORT_CHAT_URL", "https://platform.example"));
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
  });

  it("is off when the platform URL is not configured", async () => {
    vi.stubEnv("TESSERIX_SUPPORT_CHAT_URL", "");
    expect(chatEnabled()).toBe(false);
    const r = await current(who);
    expect(r).toMatchObject({ ok: false, status: 501 });
  });

  it("scopes every call to the session's tenant and user, url-encoded", async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(JSON.stringify({ data: { chat: null, messages: [] } }), { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);
    await current({ tenantId: "t 1", userId: "u&1" });
    expect(fetchMock.mock.calls[0][0]).toBe("https://platform.example/v1/customer-chats/current?tenant_id=t%201&requester_id=u%261");
  });

  it("surfaces the platform's stable error code and message", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(JSON.stringify({ error: { code: "CHAT_CLOSED", message: "this chat has ended" } }), { status: 409 })));
    expect(await send(who, "c", "hi", "k")).toEqual({ ok: false, status: 409, code: "CHAT_CLOSED", message: "this chat has ended" });
  });

  it("degrades to an unavailable result when the platform cannot be reached", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("boom")));
    expect(await current(who)).toMatchObject({ ok: false, status: 502, code: "unreachable" });
  });
});
