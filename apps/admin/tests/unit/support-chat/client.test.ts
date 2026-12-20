import { createHash } from "node:crypto";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { chatEnabled, current, events, thread, send } from "@/lib/api/support-chat";

const who = { tenantId: "t-1", userId: "u-1" };

describe("support chat client", () => {
  beforeEach(() => vi.stubEnv("TESSERIX_SUPPORT_CHAT_URL", "https://platform.example"));
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
  });

  it("uses a generic label without an alias key, including historical messages", async () => {
    vi.stubEnv("SESSION_ENCRYPT_KEY", "");
    vi.stubGlobal("fetch", vi.fn(async () => Response.json({ data: {
      chat: { id: "chat", assignee_name: "private.login" },
      messages: [{ author_type: "agent", author_name: "private.login", body: "Hello" }],
    } })));
    expect(await current(who)).toMatchObject({ ok: true, data: {
      chat: { assignee_name: "Support team" },
      messages: [{ author_name: "Support team", body: "Hello" }],
    } });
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

it("masks staff across history, handoffs and live events while preserving customer names", async () => {
  vi.stubEnv("TESSERIX_SUPPORT_CHAT_URL", "https://platform.example");
  vi.stubEnv("SESSION_ENCRYPT_KEY", createHash("sha256").update("chat unit test").digest("hex"));
  const chat = { id: "conversation", assignee_name: "private.login", requester_name: "Pat" };
  const message = { author_type: "agent", author_name: "private.login", body: "Hello", client_id: "private-client" };
  const customer = { author_type: "customer", author_name: "Pat", body: "Help", client_id: "retry" };
  const history = { chat, messages: [message, customer, { ...message, author_id: "internal-other", author_name: "private.other" }] };
  const live = { chat, cursor: 2, events: [
    { seq: 1, type: "typing", payload: { chat: { ...chat, assignee_id: "internal-staff" }, name: "private.login", party: "agent", typing: true } },
    { seq: 2, type: "message.created", payload: { chat, message } },
  ] };
  const replies = [history, live, history];
  vi.stubGlobal("fetch", vi.fn(async () => Response.json({ data: replies.shift() })));
  try {
    const first = await current(who);
    const batch = await events(who, chat.id, 0, 1);
    const reload = await thread(who, chat.id);
    expect(JSON.stringify([first, batch, reload])).not.toMatch(/private|internal-|assignee_id|author_id/);
    if (!first.ok || !batch.ok || !reload.ok) throw Error("missing chat");
    const alias = first.data.chat?.assignee_name;
    expect(alias).toMatch(/^Support [A-Z][a-z]+ [0-9]{3}$/);
    expect(first.data.messages[0]).toMatchObject({ author_name: alias, body: "Hello" });
    expect(first.data.messages[1]).toMatchObject(customer);
    expect(first.data.messages[2].author_name).not.toBe(alias);
    expect(reload.data).toEqual(first.data);
    expect(batch.data.chat).toMatchObject({ assignee_name: alias, requester_name: "Pat" });
    expect(batch.data.events[0].payload).toEqual({ party: "agent", typing: true });
    expect(batch.data.events[1].payload.message).toMatchObject({ author_name: alias });
  } finally {
    vi.unstubAllGlobals();
    vi.unstubAllEnvs();
  }
});
