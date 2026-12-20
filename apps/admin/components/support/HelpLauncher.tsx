"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { HelpCircle } from "lucide-react";
import { Popover, PopoverContent, PopoverTrigger } from "@tesserix/web";

import { currentChatAction, type ChatActionResult } from "@/app/(admin)/support/chat/actions";
import type { ChatThread } from "@/lib/api/support-chat";
import type { SetupProgress } from "@/lib/api/marketplace-api";
import type { TenantRole } from "@/lib/api/platform-api";
import { canView } from "@/lib/auth/page-access";
import { SupportChat } from "./SupportChat";

// The sale screen needs the corner for its cart, and the chat page already is the chat.
const HIDDEN_ON = ["/sell", "/support/chat"];

const item =
  "flex min-h-11 w-full items-center rounded-md px-3 text-left text-sm text-foreground hover:bg-foreground/[0.04] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--moss-700)]";

/** Floating Help button (md and up; below md the sidebar's Support section covers it). */
export function HelpLauncher({ role, storeId }: { role?: TenantRole; storeId?: string }) {
  const pathname = usePathname() ?? "";
  const [open, setOpen] = useState(false);
  const [view, setView] = useState<"menu" | "chat">("menu");
  const [thread, setThread] = useState<ChatActionResult<ChatThread> | null>(null);
  const [setupDone, setSetupDone] = useState<boolean | null>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const setupAllowed = canView(role, "/support/assisted-setup") && !!storeId;

  // One read on first open, not a poller: the link hides once every setup step is done.
  useEffect(() => {
    if (!open || !setupAllowed || setupDone !== null) return;
    fetch(`/api/admin/stores/${storeId}/setup-progress`, { cache: "no-store" })
      .then((r) => (r.ok ? (r.json() as Promise<SetupProgress>) : null))
      .then((p) => setSetupDone(p ? p.completed_steps === p.total_steps : false))
      .catch(() => setSetupDone(false));
  }, [open, setupAllowed, setupDone, storeId]);

  if (HIDDEN_ON.some((p) => pathname === p || pathname.startsWith(p + "/"))) return null;
  if (!canView(role, "/support/chat")) return null;

  const onOpenChange = (next: boolean) => {
    setOpen(next);
    if (!next) {
      setView("menu");
      setThread(null);
      trigger.current?.focus();
    }
  };

  const chooseChat = async () => {
    setView("chat");
    setThread(await currentChatAction());
  };

  const close = () => onOpenChange(false);
  const ticketHref = canView(role, "/support/tickets/new") ? "/support/tickets/new" : "/support/tickets";

  return (
    <div className="fixed bottom-6 right-6 z-40 hidden flex-col items-end md:flex [body:has([data-passkey-offer])_&]:bottom-60">
      <Popover open={open} onOpenChange={onOpenChange}>
        <PopoverContent
          side="top"
          align="end"
          role="dialog"
          aria-label="Help"
          className={view === "chat" ? "w-[26rem] bg-background p-2" : "w-72 bg-background p-2"}
        >
          {view === "menu" ? (
            <ul className="space-y-1">
              <li>
                <button type="button" className={item} onClick={() => void chooseChat()}>
                  Chat with us
                </button>
              </li>
              <li>
                <Link href={ticketHref} className={item} onClick={close}>
                  Raise a ticket
                </Link>
              </li>
              {setupAllowed && setupDone === false && (
                <li>
                  <Link href="/support/assisted-setup" className={item} onClick={close}>
                    Help with setup
                  </Link>
                </li>
              )}
              <li>
                <Link href="/support/help" className={item} onClick={close}>
                  Help articles
                </Link>
              </li>
            </ul>
          ) : (
            <div className="space-y-2">
              {thread === null ? (
                <p role="status" className="p-3 text-sm text-foreground-secondary">Loading chat…</p>
              ) : thread.ok ? (
                <SupportChat initialChat={thread.data.chat} initialMessages={thread.data.messages} className="h-[min(32rem,65vh)]" />
              ) : (
                <p role="alert" className="p-3 text-sm text-foreground-secondary">
                  Live chat is unavailable right now. Try again shortly, or raise a ticket.
                </p>
              )}
              <Link href="/support/chat" className="block px-3 py-2 text-sm font-medium text-[color:var(--moss-700)] underline-offset-4 hover:underline" onClick={close}>
                Open full page
              </Link>
            </div>
          )}
        </PopoverContent>
        <PopoverTrigger
          ref={trigger}
          aria-label="Help"
          className="inline-flex h-12 w-12 items-center justify-center rounded-full bg-primary text-primary-foreground shadow-lg hover:bg-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--moss-700)]"
        >
          <HelpCircle className="h-5 w-5" aria-hidden="true" />
        </PopoverTrigger>
      </Popover>
    </div>
  );
}
