"use client";

import { useEffect } from "react";
import posthog from "posthog-js";

// Key merchant actions, so analytics can show where a new seller stops (page
// views alone can't: a deleted tenant's rows are purged, so the only record of
// what they did is here). Names are snake_case and never carry personal data.
export type AdminEvent =
  | "store_created"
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

/**
 * Records an admin action. A no-op until PostHog is configured and loaded.
 * Pass `beforeRedirect` when a full page navigation follows (logout after
 * account deletion): PostHog then sends at once over a beacon instead of
 * batching, so the event isn't lost with the page.
 */
export function trackEvent(
  name: AdminEvent,
  properties?: Record<string, string | number | boolean>,
  options?: { beforeRedirect?: boolean },
) {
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
 * PostHog starts after a config fetch, so this waits for it.
 */
export function useAnalyticsTenant(tenantId: string | undefined, storeId: string | undefined) {
  useEffect(() => {
    if (!tenantId) return;
    const props = { tenant_id: tenantId, store_id: storeId ?? "" };
    let tries = 0;
    const timer = setInterval(() => {
      if (posthog.__loaded) {
        posthog.identify(tenantId);
        posthog.register(props);
        // Groups let insights count sellers and stores, not browsers.
        posthog.group("tenant", tenantId);
        if (storeId) posthog.group("store", storeId);
        clearInterval(timer);
      } else if (++tries >= 20) {
        clearInterval(timer);
      }
    }, 500);
    return () => clearInterval(timer);
  }, [tenantId, storeId]);
}
