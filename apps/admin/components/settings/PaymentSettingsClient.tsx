"use client";

// PaymentSettingsClient — renders one configuration card per payment provider
// the store's country supports (read from supported_countries via the
// supported-providers API). Unconfigured providers expose "Add credentials";
// configured providers expose Edit, Test connection, and Remove.
//
// Tax configuration is folded in as a section below the providers — it's
// country-driven, so it lives next to the other country-driven settings.

import { useRouter, useSearchParams } from "next/navigation";

import type {
  PaymentConfig,
  SupportedProviders,
  TaxConfig,
} from "@/lib/api/settings-api";
import { ProviderCard } from "./ProviderCard";

// One line under each closed card before it is connected.
const PROVIDER_LINES: Record<string, string> = {
  stripe: "Cards, Apple Pay and Google Pay, paid into your Stripe account.",
  razorpay: "UPI, cards and netbanking across India.",
  paypal: "PayPal balance and cards, paid into your PayPal account.",
  square: "Cards, Apple Pay and Google Pay, paid into your Square account.",
};
import { PaymentConfigForm } from "./PaymentConfigForm";
import { StripeConnectPanel } from "./StripeConnectPanel";
import { SquareConnectPanel } from "./SquareConnectPanel";
import { paymentReadinessFor } from "@/lib/settings/payments-readiness";
import { TaxJarConfigForm } from "./TaxJarConfigForm";
import {
  disconnectSquareAction,
  disconnectStripeAction,
  removePaymentConfig,
  testPayment,
} from "@/app/(admin)/settings/payments/actions";
import { StatusBadge } from "@/components/ui/StatusBadge";

interface PaymentSettingsClientProps {
  supported: SupportedProviders;
  configs: PaymentConfig[];
  editable: boolean;
  /** The store's Razorpay webhook URL, shown in the setup guide. */
  razorpayWebhookUrl?: string;
  /** Stripe Connect is on for this stage (sellers connect by signing in). */
  stripeConnectEnabled?: boolean;
  /** Connect with Square is on for this stage (the only way to set Square up). */
  squareConnectEnabled?: boolean;
  stripeKeyMode?: "test" | "live";
  taxConfig: TaxConfig | null;
}

export function PaymentSettingsClient({
  supported,
  configs,
  editable,
  taxConfig,
  razorpayWebhookUrl,
  stripeConnectEnabled = false,
  squareConnectEnabled = false,
  stripeKeyMode,
}: PaymentSettingsClientProps) {
  const router = useRouter();
  const search = useSearchParams();
  const outcome = search.get("stripe");
  const squareOutcome = search.get("square");

  // Index existing configs by provider so each supported provider card
  // can look up its own state in O(1).
  const configByProvider = new Map(configs.map((c) => [c.provider, c]));

  return (
    <div className="space-y-10">
      {/* Payment providers — one card per country-supported provider */}
      <section className="space-y-3">
        <div className="space-y-2 border-b border-border-subtle pb-1">
          <p className="eyebrow">Payments</p>
          <h2 className="font-serif text-2xl font-medium tracking-tight text-foreground">
            Payment gateway
          </h2>
        </div>
        {supported.payment_providers.length === 0 ? (
          <p className="border-t border-border-subtle py-10 text-sm text-foreground-tertiary">
            No payment providers are currently available for{" "}
            {supported.country_name} ({supported.country_code}).
          </p>
        ) : (
          supported.payment_providers.map((provider) => {
            const cfg = configByProvider.get(provider);
            const configured = Boolean(cfg);
            // Square has no key form: without Connect with Square it can't be set up here.
            if (provider === "square" && !squareConnectEnabled && !configured) return null;
            const guided = provider === "stripe" && (stripeConnectEnabled || cfg?.connection === "connect");
            const form = (
              <PaymentConfigForm
                provider={provider}
                fixedMode={provider === "stripe" ? stripeKeyMode : undefined}
                initialMode={cfg?.mode}
                initialIsActive={cfg?.is_active ?? false}
                hasWebhookSecret={Boolean(cfg?.webhook_secret)}
                configured={configured}
                webhookUrl={
                  provider === "razorpay"
                    ? razorpayWebhookUrl
                    : provider === "paypal"
                      ? razorpayWebhookUrl?.replace(/\/razorpay$/, "/paypal") // same route, provider last
                      : undefined
                }
              />
            );
            const returned =
              editable &&
              ((guided && (outcome === "connected" || outcome === "failed")) ||
                (provider === "square" && (squareOutcome === "connected" || squareOutcome === "failed")));
            // Everything between this gateway and a recorded payment. Only
            // shown once credentials exist — "no gateway" is already plain
            // from the card's own Add-credentials state.
            const blockers = configured ? paymentReadinessFor(cfg) : [];

            return (
              <ProviderCard
                key={returned ? provider + (provider === "square" ? squareOutcome : outcome) : provider}
                initiallyExpanded={returned}
                setupLabel="Set up"
                providerName={provider}
                isActive={cfg?.is_active ?? false}
                maskedKey=""
                description={
                  cfg
                    ? cfg.connection === "connect"
                      ? (cfg.stripe_account_id ?? cfg.square_merchant_id)
                      : [cfg.api_key, provider === "paypal" ? "" : cfg.webhook_secret ? "Webhook set" : "No webhook secret"].filter(Boolean).join(" · ")
                    : PROVIDER_LINES[provider]
                }
                status={
                  !cfg ? undefined : cfg.connection === "connect" && !cfg.is_active ? (
                    <StatusBadge tone="warning">Reconnect needed</StatusBadge>
                  ) : blockers.length > 0 ? (
                    <StatusBadge tone="warning">Needs attention</StatusBadge>
                  ) : !cfg.is_active ? (
                    <>
                      <StatusBadge tone="neutral">Paused</StatusBadge>
                      <StatusBadge tone={cfg.mode === "live" ? "success" : "warning"}>
                        {cfg.mode === "live" ? "Live mode" : "Test mode"}
                      </StatusBadge>
                    </>
                  ) : undefined
                }
                mode={cfg?.mode ?? "test"}
                configured={configured}
                onRemove={
                  configured
                    ? async () => {
                        if (!editable) return;
                        // Surface the failure rather than refreshing over it:
                        // this DELETE was 401 for months and looked like a no-op.
                        // One-click Stripe: disconnect, which also revokes Mark8ly's access in Stripe.
                        const result =
                          provider === "square"
                            ? await disconnectSquareAction()
                            : cfg?.connection === "connect"
                              ? await disconnectStripeAction()
                              : await removePaymentConfig(provider);
                        if (!result.ok) {
                          return { ok: false, message: result.message };
                        }
                        router.refresh();
                        return { ok: true };
                      }
                    : undefined
                }
                onTest={
                  configured
                    ? async () => {
                        const result = await testPayment(provider);
                        if (!result.ok) {
                          return { success: false, error: result.message };
                        }
                        return {
                          success: result.success,
                          error: result.error,
                        };
                      }
                    : undefined
                }
                banner={
                  blockers.length > 0 ? (
                    <div
                      role="status"
                      className="mb-5 space-y-2 rounded-md border border-[color:var(--signal,#B7410E)]/25 bg-[color:var(--signal,#B7410E)]/[0.04] px-4 py-3"
                    >
                      <p className="text-sm font-medium text-foreground">
                        {blockers.some(
                          (b) => b.severity === "silently_loses_orders",
                        )
                          ? "This gateway can take payments it will not record"
                          : "This gateway isn’t taking payments yet"}
                      </p>
                      <ul className="space-y-1 text-sm text-foreground-secondary">
                        {blockers.map((b) => (
                          <li key={b.code} className="flex gap-2">
                            <span aria-hidden="true">&middot;</span>
                            <span>{b.message}</span>
                          </li>
                        ))}
                      </ul>
                    </div>
                  ) : null
                }
              >
                {editable ? (
                  <>
                  {provider === "square" ? (
                    <SquareConnectPanel key={cfg?.square_merchant_id} config={cfg} />
                  ) : guided ? (
                    <StripeConnectPanel
                      key={cfg?.stripe_account_id}
                      config={cfg}
                      advanced={
                        cfg?.connection !== "connect" && (
                          <details>
                            <summary className="cursor-pointer text-sm font-medium">Use API keys instead (advanced)</summary>
                            <div className="mt-4">{form}</div>
                          </details>
                        )
                      }
                    />
                  ) : (
                    form
                  )}
                  </>
                ) : (
                  <p className="text-sm text-foreground-tertiary">
                    You do not have permission to edit this configuration.
                  </p>
                )}
              </ProviderCard>
            );
          })
        )}
      </section>

      {/* Tax — country-driven, folded in from the old /settings/tax page */}
      <TaxSection
        countryCode={supported.country_code}
        taxConfig={taxConfig}
        editable={editable}
      />
    </div>
  );
}

// ─────────────────────────────────────────────────────────────────────────
// Tax section — strategy-aware (flat_rate / india_gst / taxjar)
// ─────────────────────────────────────────────────────────────────────────

interface TaxSectionProps {
  countryCode: string;
  taxConfig: TaxConfig | null;
  editable: boolean;
}

function TaxSection({ countryCode, taxConfig, editable }: TaxSectionProps) {
  return (
    <section className="space-y-3">
      <div className="space-y-2">
        <p className="eyebrow">Tax</p>
        <h2 className="font-serif text-2xl font-medium tracking-tight text-foreground">
          Tax strategy
        </h2>
        <p className="text-sm text-foreground-tertiary">
          Tax calculation is determined by your store&apos;s country (
          {countryCode}) and cannot be changed here.
        </p>
      </div>

      {!taxConfig ? (
        <p className="border-t border-border-subtle py-5 text-sm text-foreground-tertiary">
          Unable to load tax configuration. Please try again later.
        </p>
      ) : (
        <div className="space-y-6">
          {/* Strategy summary — hairline row, not a bordered card. TaxJar
              stores skip it: the TaxJar card below already says the same. */}
          {taxConfig.strategy !== "taxjar" && (
          <div className="flex items-start gap-4 border-t border-border-subtle pt-5">
            <div className="space-y-1.5">
              <h3 className="text-xs font-semibold uppercase tracking-[0.16em] text-foreground-tertiary">
                Strategy
              </h3>
              <p className="text-sm text-foreground-secondary">
                {strategyLabel(taxConfig.strategy, countryCode)}
              </p>
            </div>
            <span className="ml-auto inline-block rounded-sm bg-[color:var(--moss-700)]/10 px-2.5 py-0.5 text-xs font-semibold uppercase tracking-wider text-[color:var(--moss-700)]">
              {taxConfig.strategy.replace(/_/g, " ")}
            </span>
          </div>
          )}

          {/* Flat-rate countries */}
          {taxConfig.strategy === "flat_rate" && taxConfig.rate != null && (
            <div className="border-t border-border-subtle pt-5">
              <h3 className="text-xs font-semibold uppercase tracking-[0.16em] text-foreground-tertiary mb-3">
                Rate
              </h3>
              <p className="font-serif text-2xl tabular-nums text-foreground">
                {taxConfig.rate}%
              </p>
              <p className="mt-2 text-sm text-foreground-tertiary">
                Applied automatically to all orders from {countryCode}.
              </p>
            </div>
          )}

          {/* India GST */}
          {taxConfig.strategy === "india_gst" && taxConfig.india_gst && (
            <div className="space-y-3 border-t border-border-subtle pt-5">
              <h3 className="text-xs font-semibold uppercase tracking-[0.16em] text-foreground-tertiary">
                India GST (automatic)
              </h3>
              <p className="max-w-prose text-sm leading-6 text-foreground-secondary">
                {taxConfig.india_gst.description}
              </p>
              <p className="text-sm text-foreground-tertiary">
                Set the HSN code and GST rate on each product to ensure correct
                tax at checkout.
              </p>
            </div>
          )}

          {/* US: TaxJar — the same provider card as the payment gateways */}
          {taxConfig.strategy === "taxjar" && (
            <div className="border-t border-border-subtle">
              <ProviderCard
                providerName="taxjar"
                setupLabel="Set up"
                isActive={taxConfig.taxjar?.is_active ?? false}
                maskedKey=""
                mode={taxConfig.taxjar?.mode ?? "live"}
                configured={taxConfig.taxjar?.configured ?? false}
                description={
                  taxConfig.taxjar?.configured
                    ? taxConfig.taxjar.api_key
                    : "Sales tax at checkout, worked out by TaxJar from the buyer’s address."
                }
              >
                {editable ? (
                  <TaxJarConfigForm
                    existingMode={taxConfig.taxjar?.mode}
                    isConfigured={taxConfig.taxjar?.configured ?? false}
                  />
                ) : (
                  <p className="text-sm text-foreground-tertiary">
                    You do not have permission to edit tax configuration.
                  </p>
                )}
              </ProviderCard>
            </div>
          )}
        </div>
      )}
    </section>
  );
}

function strategyLabel(strategy: string, countryCode: string): string {
  switch (strategy) {
    case "flat_rate":
      return `A flat VAT/GST rate is applied to all orders from ${countryCode}.`;
    case "india_gst":
      return "India GST rates are applied per-product based on HSN codes.";
    case "taxjar":
      return "US sales tax is calculated via TaxJar based on customer location.";
    default:
      return `Tax strategy: ${strategy}`;
  }
}
