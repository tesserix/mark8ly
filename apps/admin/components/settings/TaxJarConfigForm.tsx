"use client";

// TaxJarConfigForm — the panel inside the TaxJar provider card (US stores,
// tax_strategy "taxjar"). Same sections, mode toggle and footer as the
// payment gateway panels.

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { useToast } from "@/components/feedback/Toaster";
import { useCloseCard } from "./ProviderCard";
import { ModeToggle, PanelFooter, PanelSection } from "./ConnectPanel";
import { saveTaxJarConfig } from "@/app/(admin)/settings/tax/actions";

interface TaxJarConfigFormProps {
  existingMode?: string;
  isConfigured: boolean;
}

export function TaxJarConfigForm({ existingMode, isConfigured }: TaxJarConfigFormProps) {
  const router = useRouter();
  const { toast } = useToast();
  const closeCard = useCloseCard();
  const [apiKey, setApiKey] = useState("");
  const [mode, setMode] = useState<"test" | "live">(existingMode === "test" ? "test" : "live");
  const [error, setError] = useState<string | null>(null);
  const [pending, startTransition] = useTransition();

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    startTransition(async () => {
      const result = await saveTaxJarConfig({ api_key: apiKey, mode });
      if (!result.ok) {
        setError(result.message);
        return;
      }
      setApiKey("");
      router.refresh();
      toast.success("TaxJar saved");
      closeCard?.();
    });
  }

  return (
    <form onSubmit={handleSubmit} className="space-y-5">
      <PanelSection title="Account" hint="Your own TaxJar account and API token.">
        <div className="space-y-1.5">
          <label htmlFor="taxjar-api-key" className="block text-sm font-medium text-[color:var(--ink-900)]">
            API token
          </label>
          <input
            id="taxjar-api-key"
            type="password"
            autoComplete="off"
            value={apiKey}
            onChange={(e) => setApiKey(e.target.value)}
            placeholder={isConfigured ? "Enter a new token to replace the saved one" : "Your TaxJar API token"}
            required
            disabled={pending}
            className="w-full rounded-md border border-[color:var(--ink-900)]/10 bg-[color:var(--paper-200)] px-3 py-2 text-sm text-[color:var(--ink-900)] placeholder:text-[color:var(--ink-900)]/30 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--moss-700)] disabled:opacity-50"
          />
          <p className="mt-1 text-xs text-[color:var(--ink-900)]/50">
            In TaxJar: Account → TaxJar API. Use a sandbox token with Test mode.
          </p>
        </div>
        <ModeToggle
          value={mode}
          disabled={pending}
          onChange={setMode}
          hint={mode === "live" ? "Live works out real tax for every order." : "Test uses the TaxJar sandbox."}
        />
      </PanelSection>

      {error && (
        <div
          role="alert"
          className="rounded-md border border-[color:var(--signal)]/30 bg-[color:var(--signal)]/[0.06] px-4 py-2.5 text-sm text-[color:var(--signal)]"
        >
          {error}
        </div>
      )}

      <PanelFooter label={isConfigured ? "Save" : "Save and connect"} pending={pending} disabled={!apiKey.trim()} />
    </form>
  );
}
