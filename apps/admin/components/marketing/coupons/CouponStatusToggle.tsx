"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";

/** Turn a paused code on, or stop a live one. Expired codes stay as they are. */
export function CouponStatusToggle({ id, status }: { id: string; status: string }) {
  const router = useRouter();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  if (status !== "active" && status !== "disabled") return null;
  const enabling = status === "disabled";

  async function toggle() {
    setPending(true);
    setError("");
    const res = await fetch(`/api/marketing/coupons/${encodeURIComponent(id)}/status`, {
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
        {pending ? "Saving…" : enabling ? "Turn on" : "Turn off"}
      </button>
      <p className="text-xs text-foreground-tertiary">
        {enabling
          ? "This code is off. Customers can use it once you turn it on."
          : "Stops customers using this code. Orders already placed keep their discount."}
      </p>
      {error ? (
        <p role="alert" className="text-sm text-[color:var(--danger)]">
          {error}
        </p>
      ) : null}
    </div>
  );
}
