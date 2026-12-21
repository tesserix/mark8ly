"use client";

import { useEffect, useState } from "react";
import Link from "next/link";

import { currentRelease } from "@/lib/releases";

// shortcut: seen state is per browser, not per account; move server-side if merchants see the dot twice.
const SEEN_KEY = "mark8ly:release-seen";
const SEEN_EVENT = "mark8ly:release-seen";

/** Sidebar footer link to What's new, with a dot until the current release has been opened. */
export function VersionLink() {
  const [unseen, setUnseen] = useState(false);

  useEffect(() => {
    const check = () => setUnseen(localStorage.getItem(SEEN_KEY) !== currentRelease.version);
    check();
    window.addEventListener(SEEN_EVENT, check);
    return () => window.removeEventListener(SEEN_EVENT, check);
  }, []);

  return (
    <Link
      href="/whats-new"
      aria-label={unseen ? `What's new in ${currentRelease.version} (new)` : `What's new in ${currentRelease.version}`}
      className="flex items-center justify-center gap-2 px-2 py-1 text-xs tabular-nums text-foreground-tertiary hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--moss-700)] group-data-[collapsible=icon]:hidden"
    >
      <span>{currentRelease.version}</span>
      {unseen && (
        <span className="inline-flex items-center gap-1 text-[color:var(--moss-700)]">
          <span className="h-1.5 w-1.5 rounded-full bg-[color:var(--moss-700)]" aria-hidden="true" />
          New
        </span>
      )}
    </Link>
  );
}

/** Rendered on the What's new page: marks the current release as seen. */
export function MarkReleaseSeen() {
  useEffect(() => {
    localStorage.setItem(SEEN_KEY, currentRelease.version);
    window.dispatchEvent(new Event(SEEN_EVENT));
  }, []);
  return null;
}
