import { describe, it, expect, vi, afterEach } from "vitest";
import { renderHook } from "@testing-library/react";

const ph = vi.hoisted(() => ({
  __loaded: false,
  capture: vi.fn(),
  identify: vi.fn(),
  register: vi.fn(),
  group: vi.fn(),
}));
vi.mock("posthog-js", () => ({ default: ph }));

import { trackEvent, useAnalyticsTenant } from "./analytics";

afterEach(() => {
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

  it("identifies by tenant ID and registers tenant/store, once", () => {
    vi.useFakeTimers();
    ph.__loaded = true;
    renderHook(() => useAnalyticsTenant("t-1", "s-1"));
    vi.advanceTimersByTime(2000);

    expect(ph.identify).toHaveBeenCalledExactlyOnceWith("t-1");
    expect(ph.register).toHaveBeenCalledExactlyOnceWith({ tenant_id: "t-1", store_id: "s-1" });
    expect(ph.group).toHaveBeenCalledWith("tenant", "t-1");
    expect(ph.group).toHaveBeenCalledWith("store", "s-1");
  });

  it("skips the store group when no store is selected", () => {
    vi.useFakeTimers();
    ph.__loaded = true;
    renderHook(() => useAnalyticsTenant("t-1", undefined));
    vi.advanceTimersByTime(2000);

    expect(ph.group).toHaveBeenCalledExactlyOnceWith("tenant", "t-1");
  });
});

describe("trackEvent", () => {
  it("is a no-op when analytics isn't loaded", () => {
    expect(() => trackEvent("domain_added")).not.toThrow();
  });
});

describe("useAnalyticsTenant", () => {
  it("waits for PostHog to start, then identifies once", () => {
    vi.useFakeTimers();
    renderHook(() => useAnalyticsTenant("t-1", "s-1"));
    vi.advanceTimersByTime(1000);
    expect(ph.identify).not.toHaveBeenCalled();

    ph.__loaded = true;
    vi.advanceTimersByTime(2000);
    expect(ph.identify).toHaveBeenCalledExactlyOnceWith("t-1");
  });

  it("does nothing without a tenant", () => {
    vi.useFakeTimers();
    ph.__loaded = true;
    renderHook(() => useAnalyticsTenant(undefined, undefined));
    vi.advanceTimersByTime(1000);
    expect(ph.identify).not.toHaveBeenCalled();
  });
});
