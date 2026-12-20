// Live support chat with the Tesserix team, over platform-api's IAM-only function URL (signed by installSignedFetch).
// Identity (tenant, requester) always comes from the server session, never from the browser.

import { batchView, messageView, snapshotView } from "./support-chat-view";

export type ChatStatus = "queued" | "active" | "closed";
export type CloseReason = "resolved" | "customer_closed" | "customer_timeout" | "abandoned";

export interface ChatSnapshot {
  id: string;
  status: ChatStatus;
  close_reason?: CloseReason;
  tenant_name: string;
  store_name: string;
  requester_name: string;
  assignee_name?: string;
  queue_position?: number;
  agent_seen_at?: string;
  reply_deadline?: string;
  last_message_at: string;
  created_at: string;
}

export interface ChatAttachment {
  id: string;
  filename: string;
  content_type: string;
  size_bytes: number;
  status: "pending" | "scanning" | "clean" | "blocked" | "rejected";
}

export interface ChatUpload {
  attachment: ChatAttachment;
  upload_url: string;
  upload_headers: Record<string, string>;
}

export interface ChatMessage {
  id: number;
  author_type: "customer" | "agent" | "system";
  author_name: string;
  body: string;
  client_id?: string;
  created_at: string;
  attachments?: ChatAttachment[];
}

export interface ThreadStart {
  chat: ChatSnapshot;
  message: ChatMessage;
}

export interface ChatThread {
  chat: ChatSnapshot | null;
  messages: ChatMessage[];
}

export interface ChatBatch {
  events: { seq: number; type: string; payload: Record<string, unknown> }[];
  cursor: number;
  chat?: ChatSnapshot;
}

export type ChatResult<T> = { ok: true; data: T } | { ok: false; status: number; code: string; message: string };

export interface ChatIdentity {
  tenantId: string;
  userId: string;
}

function baseUrl(): string | null {
  return process.env.TESSERIX_SUPPORT_CHAT_URL || null;
}

export function chatEnabled(): boolean {
  return baseUrl() !== null;
}

async function call<T>(
  method: "GET" | "POST",
  path: string,
  who: ChatIdentity,
  body?: unknown,
  signal?: AbortSignal,
): Promise<ChatResult<T>> {
  const base = baseUrl();
  if (!base) return { ok: false, status: 501, code: "not_configured", message: "Live chat is not available yet." };
  const sep = path.includes("?") ? "&" : "?";
  const url = `${base}${path}${sep}tenant_id=${encodeURIComponent(who.tenantId)}&requester_id=${encodeURIComponent(who.userId)}`;
  try {
    const res = await fetch(url, {
      method,
      cache: "no-store",
      signal,
      headers: body === undefined ? undefined : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    const json = (await res.json().catch(() => null)) as { data?: T; error?: { code?: string; message?: string } } | null;
    if (res.ok && json?.data !== undefined) return { ok: true, data: json.data };
    return {
      ok: false,
      status: res.status,
      code: json?.error?.code ?? `http_${res.status}`,
      message: json?.error?.message ?? "Live chat is unavailable right now. Try again shortly.",
    };
  } catch {
    return { ok: false, status: 502, code: "unreachable", message: "Live chat is unavailable right now. Try again shortly." };
  }
}

function threadView({ chat, messages }: ChatThread): ChatThread {
  return { chat: chat ? snapshotView(chat) : null, messages: (messages ?? []).map(m => messageView(m, chat?.id ?? "")) };
}

function project<T>(view: (value: T) => T) {
  return (result: ChatResult<T>): ChatResult<T> => result.ok ? { ok: true, data: view(result.data) } : result;
}

export const current = (who: ChatIdentity) => call<ChatThread>("GET", "/v1/customer-chats/current", who).then(project(threadView));

export const start = (
  who: ChatIdentity,
  input: { tenantName: string; storeName: string; requesterName: string; requesterEmail: string; body: string; clientId: string },
) =>
  call<{ chat: ChatSnapshot; message: ChatMessage }>("POST", "/v1/customer-chats", who, {
    tenant_name: input.tenantName,
    store_name: input.storeName,
    requester_name: input.requesterName,
    requester_email: input.requesterEmail,
    body: input.body,
    client_id: input.clientId,
  }).then(project<ThreadStart>(({ chat, message }) => ({ chat: snapshotView(chat), message: messageView(message, chat.id) })));

export const send = (who: ChatIdentity, chatId: string, body: string, clientId: string, attachmentIds: string[] = []) =>
  call<{ message: ChatMessage }>("POST", `/v1/customer-chats/${encodeURIComponent(chatId)}/messages`, who, { body, client_id: clientId, attachment_ids: attachmentIds }).then(project<{ message: ChatMessage }>(({ message }) => ({ message: messageView(message, chatId) })));

const files = (chatId: string) => `/v1/customer-chats/${encodeURIComponent(chatId)}/attachments`;

export const requestUpload = (who: ChatIdentity, chatId: string, filename: string, contentType: string, sizeBytes: number) =>
  call<ChatUpload>("POST", files(chatId), who, { filename, content_type: contentType, size_bytes: sizeBytes });

export const completeUpload = (who: ChatIdentity, chatId: string, id: string) =>
  call<{ attachment: ChatAttachment }>("POST", `${files(chatId)}/${encodeURIComponent(id)}/complete`, who, {});

export const attachmentStatus = (who: ChatIdentity, chatId: string, id: string) =>
  call<{ attachment: ChatAttachment }>("GET", `${files(chatId)}/${encodeURIComponent(id)}`, who);

export const downloadUrl = (who: ChatIdentity, chatId: string, id: string) =>
  call<{ url: string }>("GET", `${files(chatId)}/${encodeURIComponent(id)}/download`, who);

export const typing = (who: ChatIdentity, chatId: string, on: boolean) =>
  call<{ ok: true }>("POST", `/v1/customer-chats/${encodeURIComponent(chatId)}/typing`, who, { typing: on });

export const close = (who: ChatIdentity, chatId: string) =>
  call<{ chat: ChatSnapshot }>("POST", `/v1/customer-chats/${encodeURIComponent(chatId)}/close`, who, {}).then(project<{ chat: ChatSnapshot }>(({ chat }) => ({ chat: snapshotView(chat) })));

export const events = (who: ChatIdentity, chatId: string, after: number, waitSeconds: number, signal?: AbortSignal) =>
  call<ChatBatch>("GET", `/v1/customer-chats/${encodeURIComponent(chatId)}/events?after=${after}&wait=${waitSeconds}`, who, undefined, signal).then(project<ChatBatch>(batch => batchView(batch, chatId)));

export const thread = (who: ChatIdentity, chatId: string) =>
  call<ChatThread>("GET", `/v1/customer-chats/${encodeURIComponent(chatId)}`, who).then(project(threadView));
