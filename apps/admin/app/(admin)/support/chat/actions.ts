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

export async function sendMessageAction(chatId: string, body: string, clientId: string): Promise<ChatActionResult<chat.ChatMessage>> {
  const id = await identity();
  if (!id) return SIGN_IN;
  const text = cleanBody(body);
  if (!text) return { ok: false, code: "invalid_message", message: `Write a message of up to ${MAX_BODY} characters.` };
  const r = await chat.send(id.who, chatId, text, String(clientId).slice(0, 100));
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

export async function loadThreadAction(chatId: string): Promise<ChatActionResult<chat.ChatThread>> {
  const id = await identity();
  if (!id) return SIGN_IN;
  const r = await chat.thread(id.who, chatId);
  return r.ok ? { ok: true, data: r.data } : fail(r);
}
