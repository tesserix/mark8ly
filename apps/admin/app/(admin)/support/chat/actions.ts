"use server";

import { getServerSessionContext } from "@/lib/auth/serverSession";
import * as chat from "@/lib/api/support-chat";

export type ChatActionResult<T = null> = { ok: true; data: T } | { ok: false; code: string; message: string };

const MAX_BODY = 4000;

async function identity(): Promise<{ who: chat.ChatIdentity; name: string; email: string; tenantName: string; storeName: string } | null> {
  const s = await getServerSessionContext();
  if (!s.tenantId || !s.userId) return null;
  const tenantName = s.tenantName && s.tenantName !== "your store" ? s.tenantName : "";
  return {
    who: { tenantId: s.tenantId, userId: s.userId },
    name: s.email.split("@")[0] || "Store owner",
    email: s.email,
    tenantName: tenantName || s.storeName || "Store",
    storeName: s.storeName || "",
  };
}

function fail(r: Extract<chat.ChatResult<unknown>, { ok: false }>): ChatActionResult<never> {
  return { ok: false, code: r.code, message: r.message };
}

const SIGN_IN = { ok: false, code: "unauthenticated", message: "Sign in to a store to chat with support." } as const;

function cleanBody(body: unknown): string | null {
  if (typeof body !== "string") return null;
  const t = body.trim();
  return t.length > 0 && t.length <= MAX_BODY ? t : null;
}

export async function startChatAction(body: string, clientId: string): Promise<ChatActionResult<chat.ThreadStart>> {
  const id = await identity();
  if (!id) return SIGN_IN;
  const text = cleanBody(body);
  if (!text) return { ok: false, code: "invalid_message", message: `Write a message of up to ${MAX_BODY} characters.` };
  const r = await chat.start(id.who, { tenantName: id.tenantName, storeName: id.storeName, requesterName: id.name, requesterEmail: id.email, body: text, clientId: String(clientId).slice(0, 100) });
  return r.ok ? { ok: true, data: r.data } : fail(r);
}

export async function sendMessageAction(chatId: string, body: string, clientId: string, attachmentIds: string[] = []): Promise<ChatActionResult<chat.ChatMessage>> {
  const id = await identity();
  if (!id) return SIGN_IN;
  const ids = Array.isArray(attachmentIds) ? attachmentIds.filter((x): x is string => typeof x === "string").slice(0, 5) : [];
  const text = ids.length > 0 && String(body ?? "").trim() === "" ? "" : cleanBody(body);
  if (text === null) return { ok: false, code: "invalid_message", message: `Write a message of up to ${MAX_BODY} characters.` };
  const r = await chat.send(id.who, chatId, text, String(clientId).slice(0, 100), ids);
  return r.ok ? { ok: true, data: r.data.message } : fail(r);
}

export async function typingAction(chatId: string, on: boolean): Promise<void> {
  const id = await identity();
  if (id) await chat.typing(id.who, chatId, on === true);
}

export async function closeChatAction(chatId: string): Promise<ChatActionResult<null>> {
  const id = await identity();
  if (!id) return SIGN_IN;
  const r = await chat.close(id.who, chatId);
  return r.ok ? { ok: true, data: null } : fail(r);
}

/** The open chat, if any: the live chat page and the help launcher both start from it. */
export async function currentChatAction(): Promise<ChatActionResult<chat.ChatThread>> {
  const id = await identity();
  if (!id) return SIGN_IN;
  if (!chat.chatEnabled()) return { ok: false, code: "unavailable", message: "Live chat is unavailable right now." };
  const r = await chat.current(id.who);
  return r.ok ? { ok: true, data: r.data } : fail(r);
}

export async function loadThreadAction(chatId: string): Promise<ChatActionResult<chat.ChatThread>> {
  const id = await identity();
  if (!id) return SIGN_IN;
  const r = await chat.thread(id.who, chatId);
  return r.ok ? { ok: true, data: r.data } : fail(r);
}

export async function requestUploadAction(chatId: string, filename: string, contentType: string, size: number): Promise<ChatActionResult<{ id: string; url: string; headers: Record<string, string> }>> {
  const id = await identity();
  if (!id) return SIGN_IN;
  const r = await chat.requestUpload(id.who, chatId, String(filename), String(contentType), Number(size));
  return r.ok ? { ok: true, data: { id: r.data.attachment.id, url: r.data.upload_url, headers: r.data.upload_headers } } : fail(r);
}

export async function completeUploadAction(chatId: string, attachmentId: string): Promise<ChatActionResult<null>> {
  const id = await identity();
  if (!id) return SIGN_IN;
  const r = await chat.completeUpload(id.who, chatId, attachmentId);
  return r.ok ? { ok: true, data: null } : fail(r);
}

export async function attachmentStatusAction(chatId: string, attachmentId: string): Promise<ChatActionResult<chat.ChatAttachment["status"]>> {
  const id = await identity();
  if (!id) return SIGN_IN;
  const r = await chat.attachmentStatus(id.who, chatId, attachmentId);
  return r.ok ? { ok: true, data: r.data.attachment.status } : fail(r);
}

export async function downloadAttachmentAction(chatId: string, attachmentId: string): Promise<ChatActionResult<string>> {
  const id = await identity();
  if (!id) return SIGN_IN;
  const r = await chat.downloadUrl(id.who, chatId, attachmentId);
  return r.ok ? { ok: true, data: r.data.url } : fail(r);
}
