"use client";

// PaymentConfigForm: Account → Webhook → At checkout, then Cancel · Save (see ConnectPanel).

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { useToast } from "@/components/feedback/Toaster";
import { useCloseCard } from "./ProviderCard";

import { ConnectionLine, ModeToggle, PanelFooter, PanelSection } from "./ConnectPanel";
import { ToggleSwitch } from "./BrandingSettingsClient";
import { RazorpayGuide } from "./RazorpayGuide";
import { savePaymentConfig } from "@/app/(admin)/settings/payments/actions";
import { trackEvent } from "@/lib/analytics";
import { checkRazorpayKeyId, checkRazorpayKeySecret } from "@/lib/settings/razorpay-keys";

interface PaymentConfigFormProps {
  provider: string;
  initialApiKey?: string;
  fixedMode?: "test" | "live";
  initialMode?: "test" | "live";
  initialIsActive?: boolean;
  // True when the server already has a dedicated webhook secret stored
  // for this provider. Controls the help text on the field — "keep
  // existing" vs "optional, falls back to API secret".
  hasWebhookSecret?: boolean;
  /** A config is already saved: the footer says Save, not Save and connect. */
  configured?: boolean;
  /** Razorpay: the webhook URL its guide asks the seller to paste. */
  webhookUrl?: string;
}

export function PaymentConfigForm({
  provider,
  initialApiKey = "",
  fixedMode,
  initialMode = "test",
  initialIsActive = false,
  hasWebhookSecret = false,
  configured = false,
  webhookUrl,
}: PaymentConfigFormProps) {
  const name = provider === "paypal" ? "PayPal" : provider.charAt(0).toUpperCase() + provider.slice(1);
  const router = useRouter();
  const { toast } = useToast();
  const closeCard = useCloseCard();
  const [apiKey, setApiKey] = useState(initialApiKey);
  const [secretKey, setSecretKey] = useState("");
  // Webhook secret uses tri-state semantics:
  //   untouched (never changed)   → omit from payload (backend preserves)
  //   touched, non-empty          → set to the new value
  //   touched, empty              → clear the column (backend falls back to API secret)
  const [webhookSecret, setWebhookSecret] = useState("");
  const [webhookSecretTouched, setWebhookSecretTouched] = useState(false);
  const [mode, setMode] = useState<"test" | "live">(fixedMode ?? initialMode);
  const [isActive, setIsActive] = useState(initialIsActive);
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState(false);
  const [pending, startTransition] = useTransition();

  const isRazorpay = provider.toLowerCase() === "razorpay";
  const isPayPal = provider.toLowerCase() === "paypal";
  // Shown as the seller types; the server re-checks and also asks Razorpay.
  const keyIdProblem = isRazorpay && apiKey.trim() ? checkRazorpayKeyId(apiKey, mode) : null;
  const keySecretProblem = isRazorpay ? checkRazorpayKeySecret(secretKey) : null;

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    setSuccess(false);

    startTransition(async () => {
      const result = await savePaymentConfig(provider, {
        api_key: apiKey,
        secret_key: secretKey || undefined,
        // Only include webhook_secret when the user actually interacted
        // with the field. This preserves the existing stored value when
        // untouched and lets an empty-on-purpose submission clear it.
        ...(webhookSecretTouched ? { webhook_secret: webhookSecret } : {}),
        mode,
        is_active: isActive,
      });
      if (!result.ok) {
        setError(result.message);
        return;
      }
      setSuccess(true);
      trackEvent("payment_provider_saved", { provider, mode });
      setApiKey("");
      setSecretKey("");
      setWebhookSecret("");
      setWebhookSecretTouched(false);
      router.refresh();
      toast.success(`${name} saved`);
      closeCard?.();
    });
  }

  return (
    <form onSubmit={handleSubmit} className="space-y-5">
      <PanelSection title="Account" hint={`Your own ${name} account and keys.`}>
        {isRazorpay && webhookUrl && <RazorpayGuide webhookUrl={webhookUrl} part="account" />}
      {/* Stripe has only ONE non-webhook secret (the "Secret key", sk_…),
          and the REST API explicitly rejects publishable keys (pk_…).
          So we relabel the API key field as "Secret API key" and hide
          the redundant Secret key field. Razorpay/PayPal both genuinely
          have a separate Key + Secret, so they keep the two-field layout. */}
      {provider.toLowerCase() === "stripe" ? (
        <FieldGroup label="Secret API key" htmlFor={`${provider}-api-key`}>
          <input
            id={`${provider}-api-key`}
            type="password"
            autoComplete="off"
            value={apiKey}
            onChange={(e) => { setApiKey(e.target.value); setSuccess(false); }}
            placeholder={mode === "live" ? "rk_live_… or sk_live_…" : "rk_test_… or sk_test_…"}
            required
            disabled={pending}
            className="w-full rounded-md border border-[color:var(--ink-900)]/10 bg-[color:var(--paper-200)] px-3 py-2 text-sm text-[color:var(--ink-900)] placeholder:text-[color:var(--ink-900)]/30 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--moss-700)] disabled:opacity-50"
          />
          <p className="text-xs text-[color:var(--ink-900)]/50 mt-1">
            {mode === "live" ? "Live mode processes real payments. " : "Use the Stripe sandbox for this store. "}
            Use a restricted key (<code>rk_</code>) with Checkout Sessions and webhook write access,
            or a secret key (<code>sk_</code>) for the selected mode. Publishable keys (<code>pk_</code>) cannot create a checkout.
          </p>
        </FieldGroup>
      ) : (
        <div className="grid gap-5 sm:grid-cols-2">
          <FieldGroup label={isRazorpay ? "Key ID" : isPayPal ? "Client ID" : "API key"} htmlFor={`${provider}-api-key`}>
            <input
              id={`${provider}-api-key`}
              type="password"
              autoComplete="off"
              value={apiKey}
              onChange={(e) => { setApiKey(e.target.value); setSuccess(false); }}
              placeholder={apiKeyPlaceholder(provider)}
              required
              disabled={pending}
              aria-invalid={keyIdProblem ? true : undefined}
              aria-describedby={keyIdProblem ? `${provider}-api-key-problem` : undefined}
              className="w-full rounded-md border border-[color:var(--ink-900)]/10 bg-[color:var(--paper-200)] px-3 py-2 text-sm text-[color:var(--ink-900)] placeholder:text-[color:var(--ink-900)]/30 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--moss-700)] disabled:opacity-50"
            />
            {keyIdProblem && (
              <p id={`${provider}-api-key-problem`} aria-live="polite" className="mt-1 text-xs text-[color:var(--signal)]">
                {keyIdProblem}
              </p>
            )}
          </FieldGroup>

          <FieldGroup label={isRazorpay ? "Key Secret" : isPayPal ? "Client secret" : "Secret key"} htmlFor={`${provider}-secret-key`}>
            <input
              id={`${provider}-secret-key`}
              type="password"
              autoComplete="off"
              value={secretKey}
              onChange={(e) => { setSecretKey(e.target.value); setSuccess(false); }}
              placeholder={secretKeyPlaceholder(provider)}
              disabled={pending}
              aria-invalid={keySecretProblem ? true : undefined}
              aria-describedby={keySecretProblem ? `${provider}-secret-key-problem` : undefined}
              className="w-full rounded-md border border-[color:var(--ink-900)]/10 bg-[color:var(--paper-200)] px-3 py-2 text-sm text-[color:var(--ink-900)] placeholder:text-[color:var(--ink-900)]/30 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--moss-700)] disabled:opacity-50"
            />
            {keySecretProblem && (
              <p id={`${provider}-secret-key-problem`} aria-live="polite" className="mt-1 text-xs text-[color:var(--signal)]">
                {keySecretProblem}
              </p>
            )}
            <p className="text-xs text-[color:var(--ink-900)]/40 mt-1">
              Leave blank to keep the existing secret key.
            </p>
          </FieldGroup>
        </div>
      )}

        {/* A fixed mode is shown once, on the Connect panel; the key placeholder says which. */}
        {!fixedMode && (
          <ModeToggle
            value={mode}
            disabled={pending}
            onChange={(value) => { setMode(value); setSuccess(false); }}
            hint={mode === "live" ? "Live takes real payments." : undefined}
          />
        )}
        <ConnectionLine>Checked when you save. Use Test connection on the card any time after.</ConnectionLine>
      </PanelSection>
      <PanelSection title="Webhook" hint="So paid orders are recorded even if the shopper closes the page.">
        {isRazorpay && webhookUrl && <RazorpayGuide webhookUrl={webhookUrl} part="webhook" />}
      {isPayPal ? (
        <PayPalWebhookSteps webhookUrl={webhookUrl} />
      ) : (
      <FieldGroup
        label="Webhook signing secret"
        htmlFor={`${provider}-webhook-secret`}
      >
        <input
          id={`${provider}-webhook-secret`}
          type="password"
          autoComplete="off"
          value={webhookSecret}
          onChange={(e) => {
            setWebhookSecret(e.target.value);
            setWebhookSecretTouched(true);
            setSuccess(false);
          }}
          placeholder={webhookSecretPlaceholder(provider)}
          disabled={pending}
          className="w-full rounded-md border border-[color:var(--ink-900)]/10 bg-[color:var(--paper-200)] px-3 py-2 text-sm text-[color:var(--ink-900)] placeholder:text-[color:var(--ink-900)]/30 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--moss-700)] disabled:opacity-50"
        />
        <p className="text-xs text-[color:var(--ink-900)]/40 mt-1">
          {webhookSecretHelpText(provider, hasWebhookSecret)}
        </p>
      </FieldGroup>
      )}

      </PanelSection>
      <PanelSection title="At checkout" hint="What shoppers see.">
        <div className="flex items-start gap-3">
          <ToggleSwitch
            label={`Take payments with ${name}`}
            checked={isActive}
            onChange={(v) => { setIsActive(v); setSuccess(false); }}
            disabled={pending}
          />
          <div className="text-sm">
            <p className="font-medium">Take payments with {name}</p>
            <p className="text-xs text-foreground-secondary">Turn off to pause without removing the keys.</p>
          </div>
        </div>
      </PanelSection>
      {error && (
        <div
          role="alert"
          className="rounded-md border border-[color:var(--signal)]/30 bg-[color:var(--signal)]/[0.06] px-4 py-2.5 text-sm text-[color:var(--signal)]"
        >
          {error}
        </div>
      )}
      {success && (
        <div
          role="status"
          className="animate-in fade-in duration-300 rounded-md border border-[color:var(--moss-700)]/20 bg-[color:var(--moss-700)]/5 px-4 py-2.5 text-sm text-[color:var(--moss-700)]"
        >
          Configuration saved.
        </div>
      )}

      <PanelFooter
        label={configured ? "Save" : "Save and connect"}
        pending={pending}
        disabled={!apiKey.trim() || Boolean(keyIdProblem || keySecretProblem)}
      />
    </form>
  );
}

function FieldGroup({
  label,
  htmlFor,
  children,
}: {
  label: string;
  htmlFor: string;
  children: React.ReactNode;
}) {
  return (
    <div className="space-y-1.5">
      <label
        htmlFor={htmlFor}
        className="block text-sm font-medium text-[color:var(--ink-900)]"
      >
        {label}
      </label>
      {children}
    </div>
  );
}

function apiKeyPlaceholder(provider: string): string {
  switch (provider.toLowerCase()) {
    case "razorpay":
      return "rzp_live_…";
    case "paypal":
      return "PayPal client ID";
    default:
      return "API key";
  }
}

function secretKeyPlaceholder(provider: string): string {
  switch (provider.toLowerCase()) {
    case "razorpay":
      return "24 letters and numbers";
    case "paypal":
      return "PayPal client secret";
    default:
      return "Secret key";
  }
}

function webhookSecretPlaceholder(provider: string): string {
  switch (provider.toLowerCase()) {
    case "stripe":
      return "whsec_...";
    case "razorpay":
      return "Razorpay webhook secret";
    default:
      return "Webhook signing secret";
  }
}

function webhookSecretHelpText(
  provider: string,
  hasWebhookSecret: boolean,
): string {
  const p = provider.toLowerCase();
  if (p === "stripe") {
    return hasWebhookSecret
      ? "Leave this field untouched to keep the saved signing secret for this destination."
      : "Leave this field untouched to register the webhook automatically. For an existing destination, enter its signing secret (whsec_).";
  }
  if (hasWebhookSecret) {
    return "Leave blank to keep the existing webhook secret. Enter a new value to rotate it, or clear it to fall back to the API secret.";
  }
  if (p === "razorpay") {
    return "Paste the secret you chose when you added the webhook in Razorpay (step 5 above).";
  }
  return "Optional. When set, this secret is used for webhook signature verification instead of the API secret.";
}

// PayPal needs no webhook secret: mark8ly checks every event by asking PayPal
// about the order, so the seller only adds the URL.
function PayPalWebhookSteps({ webhookUrl }: { webhookUrl?: string }) {
  return (
    <div className="space-y-2 text-sm text-[color:var(--ink-900)]/70">
      <p>
        In the PayPal developer dashboard, open this app, go to Webhooks and add this URL with
        the events <code className="font-mono text-xs">Checkout order approved</code> and{" "}
        <code className="font-mono text-xs">Payment capture completed</code>. There is no secret to copy.
      </p>
      {webhookUrl && (
        <code className="block break-all rounded bg-[color:var(--ink-900)]/5 px-2 py-1 font-mono text-xs text-[color:var(--ink-900)]">
          {webhookUrl}
        </code>
      )}
    </div>
  );
}
