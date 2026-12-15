import { afterEach, describe, expect, it, vi } from "vitest";

const ph = vi.hoisted(() => ({ __loaded: false, identify: vi.fn(), capture: vi.fn() }));
vi.mock("posthog-js", () => ({ default: ph }));

import { captureSignupCompleted } from "./posthog";

afterEach(() => {
  ph.__loaded = false;
  vi.clearAllMocks();
});

describe("captureSignupCompleted", () => {
  it("identifies by tenant ID, then records signup_completed and the first store_created", () => {
    ph.__loaded = true;
    captureSignupCompleted("t-1");
    expect(ph.identify).toHaveBeenCalledExactlyOnceWith("t-1");
    expect(ph.capture.mock.calls).toEqual([
      ["signup_completed", { tenant_id: "t-1" }],
      ["store_created", { tenant_id: "t-1", source: "signup" }],
    ]);
    expect(ph.identify.mock.invocationCallOrder[0]).toBeLessThan(
      ph.capture.mock.invocationCallOrder[0]!,
    );
  });

  it("does nothing before PostHog has started", () => {
    captureSignupCompleted("t-1");
    expect(ph.identify).not.toHaveBeenCalled();
    expect(ph.capture).not.toHaveBeenCalled();
  });

  it("does nothing without a tenant ID", () => {
    ph.__loaded = true;
    captureSignupCompleted("");
    expect(ph.identify).not.toHaveBeenCalled();
    expect(ph.capture).not.toHaveBeenCalled();
  });
});
