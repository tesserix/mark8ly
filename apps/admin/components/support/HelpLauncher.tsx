"use client";

import { useEffect, useRef, useState, type ReactNode } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { BookOpen, ChevronRight, HelpCircle, Lightbulb, MessageCircle, Ticket, Wrench, type LucideIcon } from "lucide-react";
import { Popover, PopoverContent, PopoverTrigger } from "@tesserix/web";

import { currentChatAction, type ChatActionResult } from "@/app/(admin)/support/chat/actions";
import type { ChatThread } from "@/lib/api/support-chat";
import type { SetupProgress } from "@/lib/api/marketplace-api";
import type { TenantRole } from "@/lib/api/platform-api";
import { canView } from "@/lib/auth/page-access";
import { publicConfig } from "@/lib/config";
import { SupportChat } from "./SupportChat";

// The sale screen needs the corner for its cart, and the chat page already is the chat.
const HIDDEN_ON = ["/sell", "/support/chat"];

const item =
  "group flex min-h-14 w-full items-center gap-3 rounded-lg px-2.5 py-2 text-left text-foreground hover:bg-[var(--paper-100)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--moss-700)]";

/** Icon tile, title and a one-line hint. The parent sets aria-label, so the name stays the title. */
function Row({ icon: Icon, title, hint }: { icon: LucideIcon; title: string; hint: string }): ReactNode {
  return (
    <>
      <span className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-[var(--moss-100)] text-[var(--moss-800)]">
        <Icon className="h-4 w-4" aria-hidden="true" />
      </span>
      <span className="min-w-0 flex-1">
        <span className="block text-sm font-medium">{title}</span>
        <span className="block truncate text-xs text-foreground-secondary">{hint}</span>
      </span>
      <ChevronRight className="h-4 w-4 shrink-0 text-foreground-secondary opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100" aria-hidden="true" />
    </>
  );
}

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
  // Gated on tickets, not chat, so the button stays when live chat is switched off.
  if (!canView(role, "/support/tickets")) return null;
  const chatOn = publicConfig.supportChatEnabled && canView(role, "/support/chat");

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
  const canRaise = canView(role, "/support/tickets/new");
  const ticketHref = canRaise ? "/support/tickets/new" : "/support/tickets";

  return (
    <div className="fixed bottom-6 right-6 z-40 hidden flex-col items-end md:flex [body:has([data-passkey-offer])_&]:bottom-60">
      <Popover open={open} onOpenChange={onOpenChange}>
        <PopoverContent
          side="top"
          align="end"
          role="dialog"
          aria-label="Help"
          className={view === "chat" ? "w-[26rem] bg-background p-2 shadow-lg" : "w-80 bg-background p-2 shadow-lg"}
        >
          {view === "menu" ? (
            <div>
            <div className="px-2.5 pb-2 pt-1.5">
              <p className="font-serif text-base text-foreground">How can we help?</p>
            </div>
            <ul className="space-y-0.5 border-t border-[var(--border)] pt-1.5">
              {chatOn && (
                <li>
                  <button type="button" className={item} aria-label="Chat with us" onClick={() => void chooseChat()}>
                    <Row icon={MessageCircle} title="Chat with us" hint="Message the support team now" />
                  </button>
                </li>
              )}
              <li>
                <Link href={ticketHref} className={item} aria-label="Raise a ticket" onClick={close}>
                  <Row icon={Ticket} title="Raise a ticket" hint="Track a question by email" />
                </Link>
              </li>
              {canRaise && (
                <li>
                  <Link href="/support/tickets/new?type=feature" className={item} aria-label="Suggest a feature" onClick={close}>
                    <Row icon={Lightbulb} title="Suggest a feature" hint="Tell us what would help your store" />
                  </Link>
                </li>
              )}
              {setupAllowed && setupDone === false && (
                <li>
                  <Link href="/support/assisted-setup" className={item} aria-label="Help with setup" onClick={close}>
                    <Row icon={Wrench} title="Help with setup" hint="We set up your products for you" />
                  </Link>
                </li>
              )}
              <li>
                <Link href="/support/help" className={item} aria-label="Help articles" onClick={close}>
                  <Row icon={BookOpen} title="Help articles" hint="Guides for every part of your store" />
                </Link>
              </li>
            </ul>
            </div>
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
