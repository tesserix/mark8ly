"use client";

import posthog, { type CaptureResult } from "posthog-js";
// Web vitals and exception capture are lazy-loaded extensions. With
// disable_external_dependency_loading PostHog can't fetch them from its CDN,
// so they ship in our bundle instead. Each import only registers itself on
// window.__PosthogExtensions__ (and does nothing during server rendering).
import "posthog-js/dist/web-vitals";
import "posthog-js/dist/exception-autocapture";

// Campaign attribution is the only query data worth keeping. Every other
// parameter on these apps can carry a credential or personal data (token,
// authRequest, state, customer_email, ...), so it is dropped in the browser
// before the event is sent.
const KEEP_PARAMS = new Set([
  "utm_source",
  "utm_medium",
  "utm_campaign",
  "utm_term",
  "utm_content",
  "gclid",
  "fbclid",
  "ref",
]);

const URL_KEY = /url|pathname|referrer/i;

function scrubPath(path: string): string {
  // Storefront receipt links carry their access token in the path.
  return path.replace(/^\/r\/[^/?#]+/, "/r/:token");
}

/** Drops non-attribution query parameters and masks token path segments. */
export function scrubUrl(value: string, origin: string): string {
  if (value.startsWith("/")) {
    const url = new URL(value, origin);
    return scrubUrl(url.toString(), origin).slice(origin.length);
  }
  let url: URL;
  try {
    url = new URL(value);
  } catch {
    return value;
  }
  if (url.origin !== origin) return value;
  for (const key of [...url.searchParams.keys()]) {
    if (!KEEP_PARAMS.has(key)) url.searchParams.delete(key);
  }
  url.pathname = scrubPath(url.pathname);
  url.hash = "";
  return url.toString();
}

function scrubProps(props: Record<string, unknown> | undefined, origin: string): void {
  if (!props) return;
  for (const [key, value] of Object.entries(props)) {
    if (typeof value === "string" && URL_KEY.test(key)) props[key] = scrubUrl(value, origin);
  }
}

/** before_send hook: scrubs every URL-like property, including $set/$set_once. */
export function scrubEvent(
  event: CaptureResult | null,
  origin: string = window.location.origin,
): CaptureResult | null {
  if (!event) return event;
  scrubProps(event.properties, origin);
  scrubProps(event.$set, origin);
  scrubProps(event.$set_once, origin);
  return event;
}

/**
 * Removes the cookie and storage PostHog wrote before it ran cookieless.
 * cookieless_mode stops new writes but leaves the old ph_<key>_posthog
 * cookie (365-day expiry, set on the parent domain) and its localStorage
 * twin, which the cookie policy says we do not keep.
 */
export function clearLegacyPostHogStorage(key: string): void {
  const name = `ph_${key}_posthog`;
  try {
    window.localStorage.removeItem(name);
    window.sessionStorage.removeItem(name);
  } catch {
    // Storage unavailable; nothing to clear.
  }
  const expired = `${name}=; Max-Age=0; Path=/; SameSite=Lax`;
  document.cookie = expired;
  // The cookie was set for the parent domain (e.g. .mark8ly.com), so try
  // every parent of this host; the browser ignores the ones that don't apply.
  const parts = window.location.hostname.split(".");
  for (let i = 0; i < parts.length - 1; i++) {
    document.cookie = `${expired}; Domain=.${parts.slice(i).join(".")}`;
  }
}

/**
 * Starts PostHog once. A no-op when already started. `environment` (the
 * deploy stage) is sent on every event: development shares the production
 * project, and the project's test filter hides environment=development.
 */
export function initPostHog(key: string, host: string, environment?: string | null): void {
  if (posthog.__loaded) return;
  clearLegacyPostHogStorage(key);
  posthog.init(key, {
    api_host: host,
    person_profiles: "identified_only",
    capture_pageview: "history_change",
    capture_pageleave: true,
    // Element text can carry shopper and seller names; custom events only.
    autocapture: false,
    disable_session_recording: true,
    disable_surveys: true,
    // Page speed (LCP, INP, CLS, FCP) and uncaught errors, for the error
    // tracking and web vitals views. Neither records what a person typed.
    capture_performance: { web_vitals: true },
    capture_exceptions: true,
    // Everything ships in our bundle, so the CSP has nothing extra to allow.
    disable_external_dependency_loading: true,
    // No cookies or browser storage: the cookie policy promises no analytics
    // cookie without consent, and there is no consent banner. PostHog counts
    // visitors with a daily-salted server-side hash instead. Requires
    // "Enable cookieless tracking" in the PostHog project settings, which is on.
    cookieless_mode: "always",
    before_send: scrubEvent,
  });
  if (environment) posthog.register({ environment });
}

/**
 * Marks the end of signup and ties this anonymous visit (with its UTM
 * campaign) to the new tenant, by ID only. Admin identifies by the same
 * tenant ID, so signup and activation join into one person in PostHog.
 * A no-op when PostHog isn't running.
 */
export function captureSignupCompleted(tenantId: string): void {
  if (!posthog.__loaded || !tenantId) return;
  posthog.identify(tenantId);
  posthog.capture("signup_completed", { tenant_id: tenantId });
  // Sign-up creates the first store; admin sends the same event for later ones.
  posthog.capture("store_created", { tenant_id: tenantId, source: "signup" });
}
