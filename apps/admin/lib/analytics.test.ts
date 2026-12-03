import { describe, it, expect, vi, afterEach } from "vitest";
import { renderHook } from "@testing-library/react";

const ph = vi.hoisted(() => ({
  __loaded: false,
  capture: vi.fn(),
  identify: vi.fn(),
  register: vi.fn(),
}));
vi.mock("posthog-js", () => ({ default: ph }));

import { trackEvent, useAnalyticsTenant } from "./analytics";

type Win = { op?: (...args: unknown[]) => void };

afterEach(() => {
  delete (window as unknown as Win).op;
  ph.__loaded = false;
  vi.clearAllMocks();
  vi.useRealTimers();
});

describe("PostHog", () => {
  it("does not capture before PostHog has started", () => {
    trackEvent("domain_added");
    expect(ph.capture).not.toHaveBeenCalled();
  });

  it("captures the event once PostHog has started", () => {
    ph.__loaded = true;
    trackEvent("payment_provider_saved", { provider: "stripe" });
    expect(ph.capture).toHaveBeenCalledWith("payment_provider_saved", { provider: "stripe" }, undefined);
  });

  it("sends at once over a beacon when a full page redirect follows", () => {
    ph.__loaded = true;
    trackEvent("account_deleted", { role: "owner" }, { beforeRedirect: true });
    expect(ph.capture).toHaveBeenCalledWith(
      "account_deleted",
      { role: "owner" },
      { send_instantly: true, transport: "sendBeacon" },
    );
  });

  it("identifies by tenant ID and registers tenant/store, once, without OpenPanel", () => {
    vi.useFakeTimers();
    ph.__loaded = true;
    renderHook(() => useAnalyticsTenant("t-1", "s-1"));
    vi.advanceTimersByTime(2000);

    expect(ph.identify).toHaveBeenCalledExactlyOnceWith("t-1");
    expect(ph.register).toHaveBeenCalledExactlyOnceWith({ tenant_id: "t-1", store_id: "s-1" });
  });
});

describe("trackEvent", () => {
  it("is a no-op when analytics isn't loaded", () => {
    expect(() => trackEvent("domain_added")).not.toThrow();
  });

  it("forwards the event to OpenPanel when loaded", () => {
    const op = vi.fn();
    (window as unknown as Win).op = op;
    trackEvent("payment_provider_saved", { provider: "stripe" });
    expect(op).toHaveBeenCalledWith("track", "payment_provider_saved", { provider: "stripe" });
  });
});

describe("useAnalyticsTenant", () => {
  it("waits for OpenPanel, then identifies by tenant ID only, once", () => {
    vi.useFakeTimers();
    renderHook(() => useAnalyticsTenant("t-1", "s-1"));

    const op = vi.fn();
    vi.advanceTimersByTime(500);
    (window as unknown as Win).op = op;
    vi.advanceTimersByTime(500);
    vi.advanceTimersByTime(2000);

    expect(op).toHaveBeenCalledWith("identify", { profileId: "t-1" });
    expect(op).toHaveBeenCalledWith("setGlobalProperties", { tenant_id: "t-1", store_id: "s-1" });
    expect(op).toHaveBeenCalledTimes(2);
  });

  it("does nothing without a tenant", () => {
    vi.useFakeTimers();
    const op = vi.fn();
    (window as unknown as Win).op = op;
    renderHook(() => useAnalyticsTenant(undefined, undefined));
    vi.advanceTimersByTime(1000);
    expect(op).not.toHaveBeenCalled();
  });
});
