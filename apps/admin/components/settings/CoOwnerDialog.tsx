"use client";

import { useEffect, useState, useTransition } from "react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@tesserix/web";

import { cardPrimaryBtn, cardSecondaryBtn } from "@/components/settings/ProviderCard";
import { confirmCoOwner, startCoOwner } from "@/app/(admin)/settings/team/transfer-actions";

/**
 * Add or remove a co-owner (#1565). Say what changes, then take the code
 * emailed to the acting owner. Nothing changes until the code is right.
 */
export function CoOwnerDialog({
  open,
  action,
  targetEmail,
  self = false,
  onClose,
  onDone,
}: {
  open: boolean;
  action: "grant" | "revoke";
  targetEmail: string;
  /** The signed-in co-owner is stepping down. */
  self?: boolean;
  onClose: () => void;
  onDone: () => void;
}) {
  const [step, setStep] = useState<"explain" | "code">("explain");
  const [code, setCode] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [pending, startAction] = useTransition();

  useEffect(() => {
    if (open) {
      setStep("explain");
      setCode("");
      setError(null);
    }
  }, [open, targetEmail, action]);

  function sendCode() {
    setError(null);
    startAction(async () => {
      const r = await startCoOwner(action, targetEmail);
      if (!r.ok) {
        setError(r.message);
        return;
      }
      setStep("code");
    });
  }

  function submitCode(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    startAction(async () => {
      const r = await confirmCoOwner(code);
      if (!r.ok) {
        setError(r.message);
        return;
      }
      onDone();
    });
  }

  const validCode = /^\d{6}$/.test(code);
  const title =
    action === "grant"
      ? `Make ${targetEmail} a co-owner?`
      : self
        ? "Step down as co-owner?"
        : `Remove ${targetEmail} as a co-owner?`;

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent>
        {step === "explain" ? (
          <div className="space-y-4">
            <DialogHeader>
              <DialogTitle>{title}</DialogTitle>
              <DialogDescription>We email you a code to confirm. Nothing changes until you enter it.</DialogDescription>
            </DialogHeader>
            <div className="space-y-3 text-sm leading-6 text-foreground-secondary">
              {action === "grant" ? (
                <>
                  <p>Co-owners can manage the team, add or remove co-owners, custom domains and app signing keys.</p>
                  <p>Billing, transferring ownership and deleting the store stay with the main owner.</p>
                  <p>A store can have up to three owners.</p>
                </>
              ) : (
                <p>{self ? "You" : "They"} stay on the team as an admin. The other owners are told by email.</p>
              )}
            </div>
            {error && (
              <p role="alert" className="text-sm text-[color:var(--signal)]">
                {error}
              </p>
            )}
            <DialogFooter>
              <button type="button" className={cardSecondaryBtn} onClick={onClose}>
                Cancel
              </button>
              <button type="button" className={cardPrimaryBtn} onClick={sendCode} disabled={pending}>
                {pending ? "Sending…" : "Email me a code"}
              </button>
            </DialogFooter>
          </div>
        ) : (
          <form onSubmit={submitCode} className="space-y-4">
            <DialogHeader>
              <DialogTitle>Enter the code</DialogTitle>
              <DialogDescription>We emailed you a 6-digit code. It expires in 10 minutes.</DialogDescription>
            </DialogHeader>
            <div className="space-y-1.5">
              <label htmlFor="coowner-code" className="block text-sm font-medium">
                Code
              </label>
              <input
                id="coowner-code"
                autoFocus
                inputMode="numeric"
                autoComplete="one-time-code"
                maxLength={6}
                value={code}
                onChange={(e) => setCode(e.target.value.trim())}
                aria-invalid={error ? true : undefined}
                className="w-full rounded-md border border-[color:var(--ink-900)]/10 bg-[color:var(--paper-200)] px-3 py-2 font-mono text-lg tracking-[0.3em]"
              />
            </div>
            {error && (
              <p role="alert" className="text-sm text-[color:var(--signal)]">
                {error}
              </p>
            )}
            <DialogFooter>
              <button type="button" className={cardSecondaryBtn} onClick={onClose}>
                Cancel
              </button>
              <button type="submit" className={cardPrimaryBtn} disabled={!validCode || pending}>
                {pending ? "Confirming…" : "Confirm"}
              </button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  );
}
