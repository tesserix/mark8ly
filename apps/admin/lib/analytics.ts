"use client";

import { useEffect } from "react";
import posthog from "posthog-js";

// Key merchant actions, so analytics can show where a new seller stops (page
// views alone can't: a deleted tenant's rows are purged, so the only record of
// what they did is here). Names are snake_case and never carry personal data.
export type AdminEvent =
  | "product_create_submitted"
  | "product_create_failed"
  | "storefront_theme_saved"
  | "domain_added"
  | "payment_provider_saved"
  // Lifecycle: why sellers leave or change plan. Properties carry enum codes
  // only (exit/survey reason, plan, role), never the free-text feedback.
  | "account_deleted"
  | "subscription_cancelled"
  | "cancellation_save_offer_accepted"
  | "plan_changed";

type OpenPanelQueue = (method: string, ...args: unknown[]) => void;

function op(): OpenPanelQueue | undefined {
  return (window as unknown as { op?: OpenPanelQueue }).op;
}

/**
 * Records an admin action. A no-op for each tool that isn't configured or loaded.
 * Pass `beforeRedirect` when a full page navigation follows (logout after
 * account deletion): PostHog then sends at once over a beacon instead of
 * batching, so the event isn't lost with the page.
 */
export function trackEvent(
  name: AdminEvent,
  properties?: Record<string, string | number | boolean>,
  options?: { beforeRedirect?: boolean },
) {
  op()?.("track", name, properties);
  if (posthog.__loaded) {
    posthog.capture(
      name,
      properties,
      options?.beforeRedirect ? { send_instantly: true, transport: "sendBeacon" } : undefined,
    );
  }
}

/**
 * Ties this browser's analytics to the tenant (and current store) by ID only,
 * so sessions can be grouped per seller without sending an email or name.
 * Both tools start after a config fetch, so this waits for each of them.
 */
export function useAnalyticsTenant(tenantId: string | undefined, storeId: string | undefined) {
  useEffect(() => {
    if (!tenantId) return;
    const props = { tenant_id: tenantId, store_id: storeId ?? "" };
    let sentOp = false;
    let sentPh = false;
    let tries = 0;
    const timer = setInterval(() => {
      const send = op();
      if (send && !sentOp) {
        send("identify", { profileId: tenantId });
        send("setGlobalProperties", props);
        sentOp = true;
      }
      if (posthog.__loaded && !sentPh) {
        posthog.identify(tenantId);
        posthog.register(props);
        sentPh = true;
      }
      if ((sentOp && sentPh) || ++tries >= 20) clearInterval(timer);
    }, 500);
    return () => clearInterval(timer);
  }, [tenantId, storeId]);
}
