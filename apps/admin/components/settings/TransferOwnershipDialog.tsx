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
import { confirmTransfer, startTransfer } from "@/app/(admin)/settings/team/transfer-actions";

/**
 * Two steps: say plainly what moves, then take the code emailed to the
 * owner. The new owner still has to accept before anything changes.
 */
export function TransferOwnershipDialog({
  open,
  targetEmail,
  onClose,
  onDone,
  startAtCode = false,
}: {
  open: boolean;
  targetEmail: string;
  /** Reopen at the code step for a transfer already awaiting its code. */
  startAtCode?: boolean;
  onClose: () => void;
  onDone: () => void;
}) {
  const [step, setStep] = useState<"explain" | "code">("explain");
  const [code, setCode] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [pending, startAction] = useTransition();

  useEffect(() => {
    if (open) {
      setStep(startAtCode ? "code" : "explain");
      setCode("");
      setError(null);
    }
  }, [open, targetEmail, startAtCode]);

  function sendCode() {
    setError(null);
    startAction(async () => {
      const r = await startTransfer(targetEmail);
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
      const r = await confirmTransfer(code);
      if (!r.ok) {
        setError(r.message);
        return;
      }
      onDone();
    });
  }

  const validCode = /^\d{6}$/.test(code);

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent>
        {step === "explain" ? (
          <div className="space-y-4">
            <DialogHeader>
              <DialogTitle>Make {targetEmail} the owner?</DialogTitle>
              <DialogDescription>
                They have 7 days to accept. Nothing changes until they do, and you can cancel before then.
              </DialogDescription>
            </DialogHeader>
            <div className="space-y-3 text-sm leading-6 text-foreground-secondary">
              <p className="font-medium text-foreground">What moves to the new owner</p>
              <ul className="list-disc space-y-1 pl-5">
                <li>The billing contact and plan. Your plan and payments stay as they are.</li>
                <li>Domains and app credentials.</li>
                <li>The right to delete the account.</li>
              </ul>
              <p>You become an admin.</p>
              <p>
                Payment and shipping accounts you connected stay as they are. Payouts go to the same bank account
                until the new owner changes them.
              </p>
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
              <label htmlFor="transfer-code" className="block text-sm font-medium">
                Code
              </label>
              <input
                id="transfer-code"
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
                {pending ? "Sending…" : "Send transfer"}
              </button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  );
}
