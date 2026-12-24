"use client";

import { useEffect, useState } from "react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@tesserix/web";
import { cardPrimaryBtn, cardSecondaryBtn } from "@/components/settings/ProviderCard";

/**
 * Asks for a link URL on the design-system dialog; never the browser's prompt().
 * onSubmit gets the trimmed URL; "" means remove the link.
 */
export function LinkDialog({
  open,
  initialUrl = "",
  onSubmit,
  onClose,
}: {
  open: boolean;
  initialUrl?: string;
  onSubmit: (url: string) => void;
  onClose: () => void;
}) {
  const [url, setUrl] = useState(initialUrl);
  useEffect(() => {
    if (open) setUrl(initialUrl);
  }, [open, initialUrl]);
  const value = url.trim();
  // Only web and mail links: a javascript: URL in body copy would run in the storefront.
  const invalid = value !== "" && !/^(https?:\/\/|mailto:|\/)/i.test(value);

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (invalid) return;
            onSubmit(value);
          }}
          className="space-y-4"
        >
          <DialogHeader>
            <DialogTitle>Add link</DialogTitle>
            <DialogDescription>Paste a web address. Leave it empty to remove the link.</DialogDescription>
          </DialogHeader>
          <div className="space-y-1.5">
            <label htmlFor="link-dialog-url" className="block text-sm font-medium">URL</label>
            <input
              id="link-dialog-url"
              autoFocus
              value={url}
              onChange={(e) => setUrl(e.target.value)}
              placeholder="https://"
              aria-invalid={invalid || undefined}
              aria-describedby={invalid ? "link-dialog-error" : undefined}
              className="w-full rounded-md border border-[color:var(--ink-900)]/10 bg-[color:var(--paper-200)] px-3 py-2 text-sm"
            />
            {invalid && (
              <p id="link-dialog-error" className="text-xs text-[color:var(--signal)]">
                Start with https://, mailto: or /
              </p>
            )}
          </div>
          <DialogFooter>
            <button type="button" className={cardSecondaryBtn} onClick={onClose}>Cancel</button>
            <button type="submit" className={cardPrimaryBtn} disabled={invalid}>Save link</button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
