// The platform is shared with the staff console. Only the fields used by
// Mark8ly may cross the server action / EventSource boundary.
import { createHmac, hkdfSync } from "node:crypto";
import type { ChatBatch, ChatMessage, ChatSnapshot } from "./support-chat";

type PlatformChat = ChatSnapshot & { assignee_id?: string };
type PlatformMessage = ChatMessage & { author_id?: string };

const names = ["Maple", "Cedar", "Willow", "Aspen", "Birch", "Hazel", "Laurel", "Rowan"];

function alias(chatId: string, displayName?: string): string {
  // Customer API responses omit operator IDs. Key the pseudonym so a
  // browser cannot test guesses of the staff login against the alias.
  const secret = process.env.SESSION_ENCRYPT_KEY;
  if (!secret || !displayName || !chatId) return "Support team";
  const key = hkdfSync("sha256", secret, chatId, "mark8ly/support-chat/alias/v1", 32);
  const seed = createHmac("sha256", Buffer.from(key)).update(displayName).digest();
  return `Support ${names[seed.readUInt8(0) % names.length]} ${100 + seed.readUInt16BE(1) % 900}`;
}

export function snapshotView(chat: PlatformChat): ChatSnapshot {
  const { id, status, close_reason, tenant_name, store_name, requester_name, queue_position,
    agent_seen_at, reply_deadline, last_message_at, created_at } = chat;
  return { id, status, close_reason, tenant_name, store_name, requester_name, queue_position,
    agent_seen_at, reply_deadline, last_message_at, created_at,
    assignee_name: chat.assignee_id || chat.assignee_name ? alias(id, chat.assignee_name) : undefined };
}

export function messageView(m: PlatformMessage, chatId: string): ChatMessage {
  const { id, author_type, body, created_at } = m;
  return {
    id, author_type, body, created_at,
    author_name: author_type === "customer" ? m.author_name : alias(chatId, m.author_name),
    client_id: author_type === "customer" ? m.client_id : undefined,
    attachments: m.attachments?.map(({ id, filename, content_type, size_bytes, status }) =>
      ({ id, filename, content_type, size_bytes, status })),
  };
}

export function batchView(batch: ChatBatch, chatId: string): ChatBatch {
  return {
    cursor: batch.cursor,
    chat: batch.chat ? snapshotView(batch.chat) : undefined,
    events: batch.events.map(({ seq, type, payload }) => {
      // Every raw event contains another copy of the private chat snapshot.
      const safe: Record<string, unknown> = {};
      if (type === "message.created" && payload.message) {
        safe.message = messageView(payload.message as PlatformMessage, chatId);
      } else if (type === "typing") {
        safe.party = payload.party === "agent" ? "agent" : "customer";
        safe.typing = payload.typing === true;
      }
      return { seq, type, payload: safe };
    }),
  };
}
