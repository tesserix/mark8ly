import { useEffect } from 'react';
import { Platform } from 'react-native';
import Constants from 'expo-constants';
import type { PostHog } from 'posthog-react-native';

/**
 * Product analytics for the merchant app, sent to the single mark8ly PostHog
 * project the web apps use. Dev and preview builds send too, tagged
 * environment=development, which the project's "Internal / Test users"
 * filter hides; only production builds report environment=production.
 *
 * Privacy matches the web: identify by tenant id only, never an email or a
 * name; no session replay; no autocapture of touches; screen names are route
 * patterns ("(tabs)/orders/[id]"), so record ids never leave the device.
 */

// Merchant actions worth a funnel. Properties carry enum codes only.
export type AppEvent =
  | 'sign_in_completed'
  | 'sign_in_failed'
  | 'store_switched'
  | 'order_status_changed'
  | 'product_create_submitted'
  | 'push_opened';

interface AnalyticsExtra {
  posthogKey?: string;
  posthogHost?: string;
  posthogEnvironment?: string;
}

let client: PostHog | null | undefined;

function extra(): AnalyticsExtra {
  return (Constants.expoConfig?.extra ?? {}) as AnalyticsExtra;
}

/** The PostHog client, or null when this build has no key (tests, demo). */
export function analytics(): PostHog | null {
  if (client !== undefined) return client;
  const { posthogKey, posthogHost, posthogEnvironment } = extra();
  if (!posthogKey || process.env.EXPO_PUBLIC_AUTH_BACKEND === 'demo') {
    client = null;
    return client;
  }
  // Loaded only when analytics is on, so builds and tests without a key
  // never touch the native storage or the SDK.
  // eslint-disable-next-line @typescript-eslint/no-require-imports
  const { PostHog: PostHogClient } = require('posthog-react-native') as typeof import('posthog-react-native');
  // eslint-disable-next-line @typescript-eslint/no-require-imports
  const AsyncStorage = require('@react-native-async-storage/async-storage').default;
  client = new PostHogClient(posthogKey, {
    host: posthogHost || 'https://eu.i.posthog.com',
    persistence: 'file',
    customStorage: AsyncStorage,
    captureAppLifecycleEvents: true,
    enableSessionReplay: false,
    personProfiles: 'identified_only',
  });
  client.register({
    environment: posthogEnvironment || 'development',
    app: 'mobile-admin',
    platform: Platform.OS,
    app_version: Constants.expoConfig?.version ?? '',
  });
  return client;
}

export function trackEvent(name: AppEvent, properties?: Record<string, string | number | boolean>): void {
  analytics()?.capture(name, properties);
}

/** Groups this device's events by seller, by id only. */
export function useAnalyticsTenant(tenantId: string | null | undefined, storeId: string | null | undefined): void {
  useEffect(() => {
    const ph = analytics();
    if (!ph || !tenantId) return;
    ph.identify(tenantId, { tenant_id: tenantId });
    ph.register({ tenant_id: tenantId, store_id: storeId ?? '' });
  }, [tenantId, storeId]);
}

/** One screen event per route pattern change. */
export function useScreenTracking(segments: string[]): void {
  const name = segments.join('/') || 'index';
  useEffect(() => {
    analytics()?.screen(name);
  }, [name]);
}

/** On sign-out, so the next merchant on this device starts anonymous. */
export function resetAnalytics(): void {
  analytics()?.reset();
}
