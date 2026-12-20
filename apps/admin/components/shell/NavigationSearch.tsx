"use client";

import { useEffect, useId, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { ArrowUpRight, Search } from "lucide-react";
import { Dialog, DialogContent, DialogDescription, DialogTitle, DialogTrigger } from "@tesserix/web";

import type { TenantRole } from "@/lib/api/platform-api";
import { createNavigationSearch, MAX_QUERY_LENGTH } from "@/lib/navigation-search";

type Props = { role: TenantRole; inStoreEnabled: boolean };

export function NavigationSearch({ role, inStoreEnabled }: Props) {
  const [open, setOpen] = useState(false);
  const [shortcut, setShortcut] = useState("Ctrl K");
  const search = useMemo(() => createNavigationSearch(role, inStoreEnabled), [role, inStoreEnabled]);

  useEffect(() => {
    if (/Mac|iPhone|iPad/.test(navigator.platform)) setShortcut("⌘ K");

    function onShortcut(event: KeyboardEvent) {
      if (
        event.defaultPrevented ||
        event.isComposing ||
        event.repeat ||
        event.altKey ||
        event.shiftKey ||
        !(event.ctrlKey || event.metaKey) ||
        event.key.toLowerCase() !== "k"
      )
        return;
      if (event.target instanceof HTMLElement && event.target.isContentEditable) return;
      if (
        !open &&
        document.querySelector('[role="dialog"][aria-modal="true"], [role="alertdialog"], dialog[open]')
      )
        return;
      event.preventDefault();
      setOpen(!open);
    }

    window.addEventListener("keydown", onShortcut);
    return () => window.removeEventListener("keydown", onShortcut);
  }, [open]);

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger
        aria-label="Search admin"
        aria-keyshortcuts="Control+k Meta+k"
        className="inline-flex h-11 min-w-11 items-center justify-center gap-2 rounded-lg border border-border-subtle px-2 text-sm text-foreground-secondary hover:bg-background focus-visible:outline-2 lg:px-3"
      >
        <Search className="size-4" aria-hidden />
        <span className="hidden lg:inline">Search admin</span>
        <kbd className="ml-4 hidden rounded border border-border-subtle px-1.5 text-xs lg:inline">
          {shortcut}
        </kbd>
      </DialogTrigger>
      {open && <SearchPanel search={search} close={() => setOpen(false)} />}
    </Dialog>
  );
}

function SearchPanel({
  search,
  close,
}: {
  search: ReturnType<typeof createNavigationSearch>;
  close: () => void;
}) {
  const [query, setQuery] = useState("");
  const [active, setActive] = useState(0);
  const listId = useId();
  const list = useRef<HTMLDivElement>(null);
  // The dirty-form guard stops the click at document capture, before Link can close us.
  useEffect(() => {
    function onInterceptedClick(event: MouseEvent) {
      if (event.defaultPrevented && event.target instanceof Node && list.current?.contains(event.target))
        close();
    }
    document.addEventListener("click", onInterceptedClick, true);
    return () => document.removeEventListener("click", onInterceptedClick, true);
  }, [close]);

  const selected = useRef<HTMLAnchorElement>(null);
  const results = query.trim()
    ? search(query)
    : ["products", "orders", "customers", "help center"].flatMap((term) => search(term).slice(0, 1));
  const index = active < results.length ? active : 0;

  return (
    <DialogContent showCloseButton className="top-[8dvh] max-h-[88dvh] translate-y-0 overflow-y-auto">
      <DialogTitle>Search admin</DialogTitle>
      <DialogDescription className="sr-only">
        Find a page. Use the arrow keys to select it and Enter to open it.
      </DialogDescription>
      <div className="flex items-center gap-3 rounded-lg border border-border-subtle px-3 focus-within:ring-2 focus-within:ring-[var(--moss-700)]">
        <Search aria-hidden className="size-5 text-foreground-secondary" />
        <input
          autoFocus
          role="combobox"
          aria-label="Search admin pages"
          aria-expanded="true"
          aria-autocomplete="list"
          aria-controls={listId}
          aria-activedescendant={results.length ? listId + index : undefined}
          placeholder="Try support, shipping or coupons"
          className="h-12 min-w-0 flex-1 bg-transparent text-base outline-none"
          value={query}
          maxLength={MAX_QUERY_LENGTH}
          onChange={(event) => {
            setQuery(event.target.value);
            setActive(0);
            if (list.current) list.current.scrollTop = 0;
          }}
          onKeyDown={(event) => {
            if (event.nativeEvent.isComposing || !results.length) return;
            if (event.key === "Enter") {
              event.preventDefault();
              selected.current?.click();
            } else if (event.key === "ArrowDown" || event.key === "ArrowUp") {
              event.preventDefault();
              const delta = event.key === "ArrowDown" ? 1 : -1;
              const next = (index + delta + results.length) % results.length;
              setActive(next);
              document.getElementById(listId + next)?.scrollIntoView?.({ block: "nearest" });
            }
          }}
        />
      </div>
      <p role="status" className="text-sm text-foreground-secondary">
        {!query.trim()
          ? "Quick links"
          : !results.length
            ? "No results. Try a page name or a shorter term."
            : results.length === 1
              ? "1 result"
              : results.length + " results"}
      </p>
      <div
        ref={list}
        id={listId}
        role="listbox"
        aria-label="Admin pages"
        className="max-h-[45dvh] overflow-y-auto"
      >
        {results.map(({ href, label, section }, i) => (
          <Link
            key={href}
            id={listId + i}
            ref={index === i ? selected : undefined}
            href={href}
            prefetch={false}
            tabIndex={-1}
            role="option"
            aria-selected={index === i}
            onClick={close}
            className="flex min-h-12 items-center justify-between gap-3 rounded-lg px-3 py-2 hover:bg-foreground/5 aria-selected:bg-foreground/10"
          >
            <span>
              <span className="block text-sm font-medium">{label}</span>
              {section && <span className="block text-xs text-foreground-secondary">{section}</span>}
            </span>
            <ArrowUpRight aria-hidden className="size-4 text-foreground-secondary" />
          </Link>
        ))}
      </div>
      <div
        aria-hidden
        className="hidden gap-4 border-t border-border-subtle pt-3 text-xs text-foreground-secondary sm:flex"
      >
        <span>↑ ↓ Select</span>
        <span>Enter Open</span>
        <span>Esc Close</span>
      </div>
    </DialogContent>
  );
}
