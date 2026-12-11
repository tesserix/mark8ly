import { afterEach, describe, expect, it, vi } from "vitest";

const ph = vi.hoisted(() => ({ __loaded: false, init: vi.fn(), register: vi.fn() }));
vi.mock("posthog-js", () => ({ default: ph }));
vi.mock("posthog-js/dist/web-vitals", () => ({}));
vi.mock("posthog-js/dist/exception-autocapture", () => ({}));

import { initPostHog } from "./posthog";

afterEach(() => {
  ph.__loaded = false;
  vi.clearAllMocks();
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
