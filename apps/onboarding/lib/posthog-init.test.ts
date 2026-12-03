import { afterEach, describe, expect, it, vi } from "vitest";

const ph = vi.hoisted(() => ({ __loaded: false, init: vi.fn() }));
vi.mock("posthog-js", () => ({ default: ph }));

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

  it("does not start twice", () => {
    ph.__loaded = true;
    initPostHog("phc_test", "https://eu.i.posthog.com");
    expect(ph.init).not.toHaveBeenCalled();
  });
});
