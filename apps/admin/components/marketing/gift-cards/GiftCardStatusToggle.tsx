"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";

/** Disable a lost or misused card, or turn it back on. */
export function GiftCardStatusToggle({ id, status }: { id: string; status: string }) {
  const router = useRouter();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  if (status !== "active" && status !== "disabled") return null;
  const enabling = status === "disabled";

  async function toggle() {
    setPending(true);
    setError("");
    const res = await fetch(`/api/marketing/gift-cards/${encodeURIComponent(id)}/status`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ enabled: enabling }),
    });
    setPending(false);
    if (!res.ok) {
      const body = (await res.json().catch(() => null)) as { message?: string } | null;
      setError(body?.message ?? "Something went wrong. Try again.");
      return;
    }
    router.refresh();
  }

  return (
    <div className="flex flex-col gap-2">
      <button
        type="button"
        onClick={toggle}
        disabled={pending}
        className="inline-flex w-fit items-center rounded-md border border-border px-4 py-2 text-sm font-medium text-foreground transition-colors hover:bg-ink-900/[0.04] disabled:opacity-50"
      >
        {pending ? "Saving…" : enabling ? "Enable card" : "Disable card"}
      </button>
      <p className="text-xs text-foreground-tertiary">
        {enabling
          ? "Disabled cards can't be redeemed until you enable them again."
          : "Stops the card being redeemed. The balance is kept."}
      </p>
      {error ? (
        <p role="alert" className="text-sm text-[color:var(--danger)]">
          {error}
        </p>
      ) : null}
    </div>
  );
}
