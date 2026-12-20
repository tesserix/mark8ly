import { describe, expect, it } from "vitest";

import { agentOnline, closeNotice, mergeMessages, minutesLeft, nextTyping, TYPING_TTL_MS } from "@/components/support/chat-state";
import type { ChatMessage, ChatSnapshot } from "@/lib/api/support-chat";

const msg = (id: number, at: string, extra: Partial<ChatMessage> = {}): ChatMessage => ({ id, author_type: "agent", author_name: "A", body: "x", created_at: at, ...extra });

describe("mergeMessages", () => {
  it("does not duplicate a message replayed by the stream", () => {
    const a = msg(1, "2026-12-01T09:00:00Z");
    expect(mergeMessages(mergeMessages([], [a]), [a, a])).toHaveLength(1);
  });

  it("replaces the optimistic copy with the saved one by client id", () => {
    const pending = { ...msg(-5, "2026-12-01T09:00:05Z", { author_type: "customer", client_id: "c1" }), pending: true };
    const saved = msg(9, "2026-12-01T09:00:06Z", { author_type: "customer", client_id: "c1" });
    const out = mergeMessages([pending], [saved]);
    expect(out).toHaveLength(1);
    expect(out[0].id).toBe(9);
    expect(out[0].pending).toBeUndefined();
  });

  it("orders by time with unsent messages last", () => {
    const out = mergeMessages([{ ...msg(-1, "2026-12-01T09:00:00Z"), pending: true }], [msg(2, "2026-12-01T09:05:00Z"), msg(1, "2026-12-01T09:01:00Z")]);
    expect(out.map((m) => m.id)).toEqual([1, 2, -1]);
  });
});

describe("presence and typing", () => {
  const chat = (seen?: string) => ({ agent_seen_at: seen }) as ChatSnapshot;
  it("treats an agent seen within a minute as online", () => {
    const now = Date.parse("2026-12-01T09:01:00Z");
    expect(agentOnline(chat("2026-12-01T09:00:30Z"), now)).toBe(true);
    expect(agentOnline(chat("2026-12-01T08:59:00Z"), now)).toBe(false);
    expect(agentOnline(chat(undefined), now)).toBe(false);
    expect(agentOnline(null, now)).toBe(false);
  });

  it("shows typing for a few seconds and clears it when the agent's message lands", () => {
    const on = nextTyping(0, { type: "typing", payload: { party: "agent", typing: true } }, 1000);
    expect(on).toBe(1000 + TYPING_TTL_MS);
    expect(nextTyping(on, { type: "message.created", payload: { message: { author_type: "agent" } } }, 2000)).toBe(0);
    expect(nextTyping(on, { type: "typing", payload: { party: "customer", typing: true } }, 2000)).toBe(on);
  });
});

describe("timeout copy", () => {
  it("counts the minutes left, never below zero", () => {
    const now = Date.parse("2026-12-01T09:00:00Z");
    expect(minutesLeft("2026-12-01T09:29:10Z", now)).toBe(30);
    expect(minutesLeft("2026-12-01T08:00:00Z", now)).toBe(0);
    expect(minutesLeft(undefined, now)).toBeNull();
  });

  it("explains each way a chat can end", () => {
    expect(closeNotice("customer_timeout")).toMatch(/30 minutes/);
    expect(closeNotice("resolved")).toMatch(/support team/);
    expect(closeNotice("abandoned")).toMatch(/queue/);
  });
});
