"use client";

import { useCallback, useEffect, useRef, useState } from "react";

import type { ChatBatch, ChatMessage, ChatSnapshot } from "@/lib/api/support-chat";
import {
  attachmentStatusAction,
  closeChatAction,
  completeUploadAction,
  downloadAttachmentAction,
  loadThreadAction,
  requestUploadAction,
  sendMessageAction,
  startChatAction,
  typingAction,
} from "@/app/(admin)/support/chat/actions";
import { Button } from "@tesserix/web";
import { MessageList, Composer, ChatFrame, Notice, PresenceDot, StatusBadge, type ChatBubble } from "@/components/chat/chat-kit";
import { toChatFiles, useAttachments, useScanPolling } from "@/components/chat/chat-files";
import { agentOnline, closeNotice, mergeMessages, minutesLeft, nextTyping, type PendingMessage } from "./chat-state";

const MAX_BODY = 4000;

function newId(): string {
  return crypto.randomUUID();
}

export function SupportChat({
  initialChat,
  initialMessages,
  className = "h-[72vh] min-h-[30rem]",
}: {
  initialChat: ChatSnapshot | null;
  initialMessages: ChatMessage[];
  className?: string;
}) {
  const [chat, setChat] = useState<ChatSnapshot | null>(initialChat);
  const [messages, setMessages] = useState<PendingMessage[]>(initialMessages);
  const [draft, setDraft] = useState("");
  const [error, setError] = useState("");
  const [typingUntil, setTypingUntil] = useState(0);
  const [now, setNow] = useState(() => Date.now());
  const [connected, setConnected] = useState(true);
  const [busy, setBusy] = useState(false);
  const lastTypingSent = useRef(0);
  const open = chat !== null && chat.status !== "closed";
  const chatId = chat?.id;

  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 5_000);
    return () => clearInterval(t);
  }, []);

  const resync = useCallback(async (id: string) => {
    const r = await loadThreadAction(id);
    if (r.ok && r.data.chat) {
      setChat(r.data.chat);
      setMessages((m) => mergeMessages(m, r.data.messages));
    }
  }, []);

  useEffect(() => {
    if (!chatId || !open) return;
    let source: EventSource | null = null;
    let cancelled = false;
    let failures = 0;
    let cursor = -1;

    const connect = () => {
      if (cancelled) return;
      source = new EventSource(`/api/support-chat/events?chat=${chatId}&after=${cursor}`);
      source.addEventListener("batch", (e) => {
        failures = 0;
        setConnected(true);
        const batch = JSON.parse((e as MessageEvent).data) as ChatBatch;
        const firstConnect = cursor === -1;
        cursor = batch.cursor;
        if (batch.chat) setChat(batch.chat);
        const incoming: ChatMessage[] = [];
        for (const ev of batch.events) {
          const m = ev.payload.message as ChatMessage | undefined;
          if (ev.type === "message.created" && m) incoming.push(m);
          setTypingUntil((prev) => nextTyping(prev, ev, Date.now()));
          if (ev.type === "chat.closed") void resync(chatId);
        }
        if (incoming.length) setMessages((m) => mergeMessages(m, incoming));
        if (firstConnect) void resync(chatId);
      });
      source.onerror = () => {
        if (source?.readyState === EventSource.CLOSED) {
          source.close();
          failures += 1;
          if (failures > 1) setConnected(false);
          setTimeout(connect, Math.min(15_000, 500 * 2 ** failures));
        }
      };
    };
    connect();
    return () => {
      cancelled = true;
      source?.close();
    };
  }, [chatId, open, resync]);

  const onDraft = (value: string) => {
    setDraft(value);
    if (chatId && chat?.status === "active" && Date.now() - lastTypingSent.current > 3_000 && value.length > 0) {
      lastTypingSent.current = Date.now();
      void typingAction(chatId, true);
    }
  };

  const files = useAttachments(
    {
      request: async (name, contentType, size) => {
        const r = await requestUploadAction(chatId ?? "", name, contentType, size);
        return r.ok ? { ok: true, ...r.data } : { ok: false, message: r.message };
      },
      complete: async (id) => {
        const r = await completeUploadAction(chatId ?? "", id);
        return r.ok ? { ok: true } : { ok: false, message: r.message };
      },
    },
    open,
  );

  const scanning = messages.flatMap((m) => (m.attachments ?? []).filter((a) => a.status === "scanning" || a.status === "pending").map((a) => a.id));
  useScanPolling(
    scanning,
    async (id) => {
      const r = chatId ? await attachmentStatusAction(chatId, id) : null;
      return r?.ok ? r.data : null;
    },
    (id, status) => setMessages((all) => all.map((m) => ({ ...m, attachments: m.attachments?.map((a) => (a.id === id ? { ...a, status } : a)) }))),
  );

  const openFile = async (id: string) => {
    if (!chatId) return;
    const r = await downloadAttachmentAction(chatId, id);
    if (r.ok) window.open(r.data, "_blank", "noopener,noreferrer");
    else setError(r.message);
  };

  const submit = async () => {
    const body = draft.trim();
    if ((!body && files.readyCount === 0) || busy) return;
    setError("");
    const clientId = newId();
    const attachmentIds = files.take();
    const optimistic: PendingMessage = { id: -Date.now(), author_type: "customer", author_name: "You", body, client_id: clientId, created_at: new Date().toISOString(), pending: true };
    setMessages((m) => mergeMessages(m, [optimistic]));
    setDraft("");
    setBusy(true);
    const r = chat && open ? await sendMessageAction(chat.id, body, clientId, attachmentIds) : await startChatAction(body, clientId);
    setBusy(false);
    if (!r.ok) {
      setMessages((m) => m.map((x) => (x.client_id === clientId ? { ...x, pending: false, failed: true } : x)));
      setError(r.message);
      return;
    }
    const data = r.data;
    const saved = "chat" in data ? data.message : data;
    if ("chat" in data) setChat(data.chat);
    setMessages((m) => mergeMessages(m.filter((x) => x.client_id !== clientId), [saved]));
  };

  const endChat = async () => {
    if (!chat) return;
    const r = await closeChatAction(chat.id);
    if (!r.ok) setError(r.message);
    else await resync(chat.id);
  };

  const startNew = () => {
    setChat(null);
    setMessages([]);
    setError("");
  };

  const online = agentOnline(chat, now);
  const typing = typingUntil > now;
  const left = chat?.status === "active" ? minutesLeft(chat.reply_deadline, now) : null;
  const bubbles: ChatBubble[] = messages.map((m) => ({
    key: m.client_id ?? String(m.id),
    kind: m.author_type === "customer" ? "own" : m.author_type === "system" ? "system" : "other",
    author: m.author_name,
    body: m.body,
    at: m.created_at,
    files: toChatFiles(m.attachments),
    status: m.failed ? "failed" : m.pending ? "sending" : m.author_type === "customer" ? "sent" : undefined,
  }));

  return (
    <ChatFrame
      className={className}
      header={
        <>
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <h2 className="truncate font-serif text-lg font-medium text-foreground">
                {chat?.status === "active" ? `Chatting with ${chat.assignee_name ?? "support"}` : "Chat with Tesserix support"}
              </h2>
              {chat?.status === "queued" && <StatusBadge tone="warning">In queue</StatusBadge>}
              {chat?.status === "active" && <StatusBadge tone="success">Live</StatusBadge>}
              {chat?.status === "closed" && <StatusBadge>Ended</StatusBadge>}
            </div>
            <p className="mt-0.5 text-xs text-foreground/60" aria-live="polite">
              {chat?.status === "queued" && `You are number ${chat.queue_position ?? 1} in the queue. A team member will join shortly. You can keep this page open.`}
              {chat?.status === "active" && <PresenceDot state={online ? "online" : "away"} />}
              {!chat && "Usually answered within a few minutes during support hours."}
              {chat?.status === "closed" && closeNotice(chat.close_reason)}
            </p>
          </div>
          {open && <Button type="button" variant="outline" size="sm" onClick={endChat}>End chat</Button>}
        </>
      }
      banner={
        <>
          {!connected && open && <Notice tone="warn">Reconnecting… your messages are saved.</Notice>}
          {left !== null && <Notice>This chat closes automatically in {left} min if there is no reply.</Notice>}
        </>
      }
      footer={
        chat?.status === "closed" ? (
          <div className="border-t border-border px-4 py-3 sm:px-6">
            <Button type="button" onClick={startNew}>Start a new chat</Button>
          </div>
        ) : (
          <>
            {error && <p role="alert" className="px-6 pt-2 text-sm text-[color:var(--danger)]">{error}</p>}
            <Composer
              value={draft}
              onChange={onDraft}
              onSend={() => void submit()}
              busy={busy}
              placeholder={open ? "Write a message" : "Describe your question to start a chat"}
              sendLabel={open ? "Send message" : "Start chat"}
              pending={files.pending}
              onPickFiles={open ? files.add : undefined}
              onRemoveFile={files.remove}
            />
          </>
        )
      }
    >
      <MessageList
        messages={bubbles}
        onOpenFile={(id) => void openFile(id)}
        typingLabel={typing ? `${chat?.assignee_name ?? "Support"} is typing…` : undefined}
        empty={<p className="mx-auto mt-10 max-w-sm text-center text-sm text-foreground/60">Describe what you need help with. The team can see your store name and who you are.</p>}
      />
    </ChatFrame>
  );
}
