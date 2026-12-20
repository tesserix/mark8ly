import type { ChatMessage, ChatSnapshot } from "@/lib/api/support-chat";

export const PRESENCE_WINDOW_MS = 60_000;
export const TYPING_TTL_MS = 5_000;

export interface PendingMessage extends ChatMessage {
  pending?: boolean;
  failed?: boolean;
}

/** Merge messages by id or client id so a retried or replayed send never shows twice. */
export function mergeMessages(current: PendingMessage[], incoming: ChatMessage[]): PendingMessage[] {
  const out = [...current];
  for (const m of incoming) {
    const i = out.findIndex((x) => x.id === m.id || (m.client_id && x.client_id === m.client_id && x.author_type === m.author_type));
    if (i >= 0) out[i] = { ...m };
    else out.push({ ...m });
  }
  return out.sort((a, b) => (a.pending ? 1 : 0) - (b.pending ? 1 : 0) || a.created_at.localeCompare(b.created_at) || a.id - b.id);
}

export function agentOnline(chat: ChatSnapshot | null, now: number): boolean {
  return !!chat?.agent_seen_at && now - Date.parse(chat.agent_seen_at) < PRESENCE_WINDOW_MS;
}

export function closeNotice(reason: ChatSnapshot["close_reason"]): string {
  switch (reason) {
    case "resolved": return "The support team ended this chat.";
    case "customer_timeout": return "This chat closed because there was no reply for 30 minutes.";
    case "abandoned": return "This chat closed because you left the queue.";
    default: return "You ended this chat.";
  }
}

export function minutesLeft(deadline: string | undefined, now: number): number | null {
  if (!deadline) return null;
  return Math.max(0, Math.ceil((Date.parse(deadline) - now) / 60_000));
}

/** Applies one stream event to the typing indicator. */
export function nextTyping(prev: number, ev: { type: string; payload: Record<string, unknown> }, now: number): number {
  if (ev.type === "message.created" && (ev.payload.message as { author_type?: string } | undefined)?.author_type === "agent") return 0;
  if (ev.type !== "typing" || ev.payload.party !== "agent") return prev;
  return ev.payload.typing === true ? now + TYPING_TTL_MS : 0;
}
