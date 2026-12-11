import { afterEach, describe, expect, it, vi } from "vitest";

const ph = vi.hoisted(() => ({ __loaded: false, init: vi.fn(), register: vi.fn(), group: vi.fn() }));
vi.mock("posthog-js", () => ({ default: ph }));
vi.mock("posthog-js/dist/web-vitals", () => ({}));
vi.mock("posthog-js/dist/exception-autocapture", () => ({}));

import { initPostHog, setAnalyticsStore } from "./posthog";

// These apps test in Node; initPostHog only ever runs in a browser, so give
// it the little of window/document that clearing old PostHog storage needs.
const cookies: string[] = [];
const removed: string[] = [];
vi.stubGlobal("document", {
  set cookie(value: string) {
    cookies.push(value);
  },
});
vi.stubGlobal("window", {
  location: { hostname: "store.mark8ly.com" },
  localStorage: { removeItem: (k: string) => removed.push(k) },
  sessionStorage: { removeItem: (k: string) => removed.push(k) },
});

afterEach(() => {
  ph.__loaded = false;
  vi.clearAllMocks();
  cookies.length = 0;
  removed.length = 0;
});

describe("initPostHog", () => {
  it("starts PostHog cookieless, without autocapture or recordings", () => {
    initPostHog("phc_test", "https://eu.i.posthog.com");
    expect(ph.init).toHaveBeenCalledOnce();
    const [key, config] = ph.init.mock.calls[0]!;
    expect(key).toBe("phc_test");
    expect(config).toMatchObject({
      api_host: "https://eu.i.posthog.com",
      cookieless_mode: "always",
      autocapture: false,
      disable_session_recording: true,
      disable_external_dependency_loading: true,
    });
  });

  it("captures web vitals and uncaught errors from the bundled extensions", () => {
    initPostHog("phc_test", "https://eu.i.posthog.com");
    const [, config] = ph.init.mock.calls[0]!;
    expect(config).toMatchObject({
      capture_performance: { web_vitals: true },
      capture_exceptions: true,
    });
  });

  it("clears the pre-cookieless PostHog cookie and storage first", () => {
    initPostHog("phc_test", "https://eu.i.posthog.com");
    expect(removed).toEqual(["ph_phc_test_posthog", "ph_phc_test_posthog"]);
    expect(cookies).toContain("ph_phc_test_posthog=; Max-Age=0; Path=/; SameSite=Lax; Domain=.mark8ly.com");
    expect(cookies).toContain("ph_phc_test_posthog=; Max-Age=0; Path=/; SameSite=Lax; Domain=.store.mark8ly.com");
  });

  it("tags every event with the deploy stage when one is given", () => {
    initPostHog("phc_test", "https://eu.i.posthog.com", "development");
    expect(ph.register).toHaveBeenCalledExactlyOnceWith({ environment: "development" });
  });

  it("registers no stage when none is given", () => {
    initPostHog("phc_test", "https://eu.i.posthog.com");
    expect(ph.register).not.toHaveBeenCalled();
  });

  it("does not start twice", () => {
    ph.__loaded = true;
    initPostHog("phc_test", "https://eu.i.posthog.com");
    expect(ph.init).not.toHaveBeenCalled();
  });
});

describe("setAnalyticsStore", () => {
  it("groups the visit by store ID once PostHog runs", () => {
    ph.__loaded = true;
    setAnalyticsStore("store-1");
    expect(ph.register).toHaveBeenCalledExactlyOnceWith({ store_id: "store-1" });
    expect(ph.group).toHaveBeenCalledExactlyOnceWith("store", "store-1");
  });

  it("does nothing before PostHog starts or without a store", () => {
    setAnalyticsStore("store-1");
    ph.__loaded = true;
    setAnalyticsStore(null);
    expect(ph.group).not.toHaveBeenCalled();
  });
});
