"use client";

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";

import { cardPrimaryBtn } from "@/components/settings/ProviderCard";
import { acceptTransfer } from "@/app/accept-transfer/actions";

export function AcceptTransferForm({ token }: { token: string }) {
  const router = useRouter();
  const [error, setError] = useState<string | null>(null);
  const [pending, start] = useTransition();

  return (
    <div className="space-y-4">
      {error && (
        <p role="alert" className="text-sm text-[color:var(--signal)]">
          {error}
        </p>
      )}
      <button
        type="button"
        className={cardPrimaryBtn}
        disabled={pending}
        onClick={() => {
          setError(null);
          start(async () => {
            const r = await acceptTransfer(token);
            if (!r.ok) {
              setError(r.message);
              return;
            }
            router.push("/settings/team");
          });
        }}
      >
        {pending ? "Accepting…" : "Accept ownership"}
      </button>
    </div>
  );
}
