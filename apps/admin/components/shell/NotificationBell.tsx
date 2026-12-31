"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import Link from "next/link";
import { formatDistanceToNow } from "date-fns";
import {
  Bell,
  ShoppingCart,
  AlertTriangle,
  RotateCcw,
  DollarSign,
  Star,
  CheckCheck,
  Settings,
  MessageSquare,
  LifeBuoy,
  Volume2,
  VolumeX,
} from "lucide-react";

// A short two-tone chime synthesized via Web Audio — no asset to ship, and
// it's a no-op if the browser blocks autoplay or lacks AudioContext.
let audioCtx: AudioContext | null = null;
function playChime() {
  try {
    const Ctx =
      window.AudioContext ||
      (window as unknown as { webkitAudioContext: typeof AudioContext })
        .webkitAudioContext;
    audioCtx = audioCtx ?? new Ctx();
    const ctx = audioCtx;
    const o = ctx.createOscillator();
    const g = ctx.createGain();
    o.connect(g);
    g.connect(ctx.destination);
    o.type = "sine";
    o.frequency.setValueAtTime(880, ctx.currentTime);
    o.frequency.setValueAtTime(1175, ctx.currentTime + 0.1);
    g.gain.setValueAtTime(0.0001, ctx.currentTime);
    g.gain.exponentialRampToValueAtTime(0.16, ctx.currentTime + 0.02);
    g.gain.exponentialRampToValueAtTime(0.0001, ctx.currentTime + 0.4);
    o.start();
    o.stop(ctx.currentTime + 0.4);
  } catch {
    /* autoplay blocked / unsupported — silent */
  }
}

interface NotificationItem {
  id: string;
  type: string;
  title: string;
  message: string | null;
  is_read: boolean;
  created_at: string;
  // resource_type + resource_id are set by the backend when a
  // notification relates to a specific record. We derive the click
  // target from this pair so clicking a "Return requested" entry lands
  // on the RMA detail, "Order cancelled" on the order page, etc.
  resource_type?: string | null;
  resource_id?: string | null;
}

// Map a notification to the admin page it should open. Returns null when
// the notification has no natural landing page.
function hrefFor(n: NotificationItem): string | null {
  const id = n.resource_id ?? "";
  // Ownership and team notices (system_alert) point at the Team page.
  if (n.resource_type === "team") return "/settings/team";
  switch (n.type) {
    case "new_order":
    case "order_cancelled":
    case "order_fulfilled":
    case "payment_received":
      if (!id) return "/orders";
      return `/orders/${id}`;
    case "return_requested":
    case "return_approved":
    case "return_rejected":
      return id
        ? `/orders/returns?highlight=${encodeURIComponent(id)}`
        : "/orders/returns";
    case "review_submitted":
      return "/customers/reviews";
    case "low_stock":
      return id ? `/products/${id}` : "/products";
    // Live chat no longer exists; these notifications have no destination.
    case "new_support_message":
    case "support_chat_pending":
    case "support_escalated":
      return null;
    case "new_ticket":
    case "ticket_reply":
      return id ? `/support/tickets/${id}` : "/support/tickets";
    default:
      return null;
  }
}

interface NotificationBellProps {
  storeId: string;
  userId: string;
  tenantId: string;
  // Staff and above; a viewer reads notifications but the API refuses mark-read.
  canMarkRead: boolean;
}

const TYPE_ICONS: Record<string, typeof Bell> = {
  new_order: ShoppingCart,
  low_stock: AlertTriangle,
  return_requested: RotateCcw,
  payment_received: DollarSign,
  review_submitted: Star,
  new_support_message: MessageSquare,
  support_chat_pending: MessageSquare,
  support_escalated: LifeBuoy,
  new_ticket: LifeBuoy,
  ticket_reply: LifeBuoy,
};

export function NotificationBell({
  storeId,
  userId,
  tenantId,
  canMarkRead,
}: NotificationBellProps) {
  const [open, setOpen] = useState(false);
  const [unreadCount, setUnreadCount] = useState(0);
  const [notifications, setNotifications] = useState<NotificationItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [muted, setMuted] = useState(false);
  const dropdownRef = useRef<HTMLDivElement>(null);
  const prevCountRef = useRef<number | null>(null);

  // Restore the per-browser mute preference.
  useEffect(() => {
    setMuted(localStorage.getItem("notif-muted") === "1");
  }, []);

  const toggleMuted = useCallback(() => {
    setMuted((m) => {
      const next = !m;
      localStorage.setItem("notif-muted", next ? "1" : "0");
      return next;
    });
  }, []);

  // Poll unread count every 30 seconds — but only while the tab is
  // visible. A backgrounded admin tab left open all day would otherwise
  // hit the unread-count endpoint ~2,880×/day per user for data that
  // won't paint until the tab is foregrounded again. Mirror the pattern
  // used in storefront OrderTimeline so both apps behave consistently.
  const fetchUnreadCount = useCallback(async () => {
    try {
      const res = await fetch(
        `/api/notifications/unread-count?storeId=${storeId}`,
        { cache: "no-store" },
      );
      if (res.ok) {
        const data = (await res.json()) as { unread_count: number };
        const next = data.unread_count ?? 0;
        const prev = prevCountRef.current;
        prevCountRef.current = next;
        // Chime only on a genuine increase (a new notification) — never on the
        // initial prime or when the count drops after marking things read.
        if (
          prev !== null &&
          next > prev &&
          localStorage.getItem("notif-muted") !== "1"
        ) {
          playChime();
        }
        setUnreadCount(next);
      }
    } catch (error: unknown) {
      console.error("NotificationBell: unread-count fetch failed", error);
    }
  }, [storeId]);

  useEffect(() => {
    let intervalId: ReturnType<typeof setInterval> | null = null;

    function startPolling() {
      if (intervalId !== null) return;
      intervalId = setInterval(fetchUnreadCount, 30_000);
    }
    function stopPolling() {
      if (intervalId === null) return;
      clearInterval(intervalId);
      intervalId = null;
    }

    // Prime once on mount so a freshly-opened tab shows current count.
    void fetchUnreadCount();
    if (document.visibilityState === "visible") startPolling();

    // On visibility/focus change: hidden → stop polling; visible →
    // re-pull immediately (catches up on what was missed) then resume.
    const onVisibilityOrFocus = () => {
      if (document.visibilityState === "visible") {
        void fetchUnreadCount();
        startPolling();
      } else {
        stopPolling();
      }
    };
    window.addEventListener("focus", onVisibilityOrFocus);
    document.addEventListener("visibilitychange", onVisibilityOrFocus);

    return () => {
      stopPolling();
      window.removeEventListener("focus", onVisibilityOrFocus);
      document.removeEventListener("visibilitychange", onVisibilityOrFocus);
    };
  }, [fetchUnreadCount]);

  // Fetch notifications when dropdown opens
  async function handleOpen() {
    setOpen((prev) => !prev);
    if (!open) {
      setLoading(true);
      try {
        const res = await fetch(
          `/api/notifications?storeId=${storeId}`,
          { cache: "no-store" },
        );
        if (res.ok) {
          const data = (await res.json()) as { notifications: NotificationItem[] };
          setNotifications(data.notifications ?? []);
        }
      } catch (error: unknown) {
        console.error("NotificationBell: list fetch failed", error);
      } finally {
        setLoading(false);
      }
    }
  }

  async function handleMarkAllRead() {
    try {
      const res = await fetch(`/api/notifications/read-all?storeId=${storeId}`, {
        method: "PATCH",
      });
      if (!res.ok) {
        console.error("NotificationBell: mark-all-read failed", res.status);
        return;
      }
      setUnreadCount(0);
      setNotifications((prev) =>
        prev.map((n) => ({ ...n, is_read: true })),
      );
    } catch (error: unknown) {
      console.error("NotificationBell: mark-all-read threw", error);
    }
  }

  // Close on outside click
  useEffect(() => {
    function handleClickOutside(e: MouseEvent) {
      if (
        dropdownRef.current &&
        !dropdownRef.current.contains(e.target as Node)
      ) {
        setOpen(false);
      }
    }
    if (open) {
      document.addEventListener("mousedown", handleClickOutside);
    }
    return () => document.removeEventListener("mousedown", handleClickOutside);
  }, [open]);

  // Close on Escape key
  useEffect(() => {
    function handleEscape(e: KeyboardEvent) {
      if (e.key === "Escape") setOpen(false);
    }
    if (open) {
      document.addEventListener("keydown", handleEscape);
    }
    return () => document.removeEventListener("keydown", handleEscape);
  }, [open]);

  return (
    <div className="relative" ref={dropdownRef}>
      <button
        type="button"
        onClick={handleOpen}
        className="relative inline-flex h-11 w-11 items-center justify-center rounded-md text-foreground-secondary transition-colors hover:bg-paper-100 hover:text-foreground"
        aria-label={`Notifications${unreadCount > 0 ? ` (${unreadCount} unread)` : ""}`}
      >
        <Bell className="h-4 w-4" aria-hidden="true" />
        {unreadCount > 0 && (
          <span className="absolute right-1.5 top-1.5 h-2 w-2 rounded-full bg-[color:var(--signal)]" />
        )}
      </button>

      {open && (
        <div className="absolute right-0 left-auto top-full z-50 mt-2 w-[calc(100vw-2rem)] sm:w-80 max-h-96 overflow-y-auto rounded-md border border-border bg-[color:var(--background-elevated)] shadow-lg">
          <div className="flex items-center justify-between border-b border-border px-4 py-3">
            <p className="text-sm font-medium text-foreground">Notifications</p>
            <div className="flex items-center gap-3">
              {canMarkRead && unreadCount > 0 && (
                <button
                  type="button"
                  onClick={handleMarkAllRead}
                  className="inline-flex items-center gap-1 text-xs font-medium text-[color:var(--moss-700)] hover:underline"
                >
                  <CheckCheck className="h-3 w-3" aria-hidden="true" />
                  Mark all read
                </button>
              )}
              <button
                type="button"
                onClick={toggleMuted}
                className="inline-flex items-center text-foreground-secondary hover:text-foreground"
                aria-label={muted ? "Unmute notification sound" : "Mute notification sound"}
                title={muted ? "Sound off" : "Sound on"}
              >
                {muted ? (
                  <VolumeX className="h-3.5 w-3.5" aria-hidden="true" />
                ) : (
                  <Volume2 className="h-3.5 w-3.5" aria-hidden="true" />
                )}
              </button>
            </div>
          </div>

          {loading ? (
            <div className="px-4 py-8 text-center text-sm text-foreground-secondary">
              Loading...
            </div>
          ) : notifications.length === 0 ? (
            <div className="px-4 py-8 text-center text-sm text-foreground-secondary">
              No notifications yet.
            </div>
          ) : (
            <ul className="divide-y divide-border">
              {notifications.map((n) => {
                const Icon = TYPE_ICONS[n.type] ?? Bell;
                const href = hrefFor(n);
                const rowContent = (
                  <>
                    <Icon
                      className="mt-0.5 h-4 w-4 shrink-0 text-foreground-secondary"
                      aria-hidden="true"
                    />
                    <div className="min-w-0 flex-1">
                      <div className="flex items-start justify-between gap-2">
                        <p className="text-sm font-medium text-foreground truncate">
                          {n.title}
                        </p>
                        {!n.is_read && (
                          <span className="mt-1.5 h-1.5 w-1.5 shrink-0 rounded-full bg-[color:var(--moss-700)]" />
                        )}
                      </div>
                      {n.message && (
                        <p className="mt-0.5 text-xs text-foreground-secondary line-clamp-2">
                          {n.message}
                        </p>
                      )}
                      <p className="mt-1 text-[10px] text-foreground-tertiary">
                        {formatDistanceToNow(new Date(n.created_at), { addSuffix: true })}
                      </p>
                    </div>
                  </>
                );
                const rowClass = `flex gap-3 px-4 py-3 ${!n.is_read ? "bg-[color:var(--paper-200)]/50" : ""} ${
                  href ? "cursor-pointer hover:bg-[color:var(--paper-100)] transition-colors" : ""
                }`;
                return (
                  <li key={n.id}>
                    {href ? (
                      <Link
                        href={href}
                        onClick={() => {
                          // Mark the one row as read locally so the dot
                          // clears without re-fetching. The server-side
                          // read state updates on next unread-count poll.
                          setNotifications((prev) =>
                            prev.map((item) =>
                              item.id === n.id
                                ? { ...item, is_read: true }
                                : item,
                            ),
                          );
                          setOpen(false);
                        }}
                        className={rowClass}
                      >
                        {rowContent}
                      </Link>
                    ) : (
                      <div className={rowClass}>{rowContent}</div>
                    )}
                  </li>
                );
              })}
            </ul>
          )}

          <div className="border-t border-border px-4 py-2">
            <Link
              href="/settings/notifications"
              onClick={() => setOpen(false)}
              className="inline-flex items-center gap-1 text-xs font-medium text-[color:var(--moss-700)] hover:underline"
            >
              <Settings className="h-3 w-3" aria-hidden="true" />
              Notification settings
            </Link>
          </div>
        </div>
      )}
    </div>
  );
}
