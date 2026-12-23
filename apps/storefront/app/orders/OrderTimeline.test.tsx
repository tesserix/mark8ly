// @vitest-environment jsdom
import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { OrderTimeline } from "@/components/OrderTimeline";

afterEach(() => { cleanup(); vi.unstubAllGlobals(); vi.useRealTimers(); });

it("refreshes Easyship when the local timeline has not changed and clears paused data", async () => {
  vi.useFakeTimers();
  let update = "Label created";
  vi.stubGlobal("fetch", vi.fn(async (url: string) => Response.json({ data: {
    timeline: [], ...(url.includes("delivery=1") ? { delivery_update: update } : {}),
  }})));
  render(<OrderTimeline orderId="one" initialTimeline={[]} />);
  await act(() => vi.advanceTimersByTimeAsync(1000));
  expect(screen.getByText("Label created")).toBeTruthy();
  update = "In transit";
  await act(() => vi.advanceTimersByTimeAsync(65000));
  expect(screen.getByText("In transit")).toBeTruthy();
  update = "";
  await act(() => vi.advanceTimersByTimeAsync(65000));
  expect(screen.queryByText("In transit")).toBeNull();
});

it("shows a Shippit status change even without a new timeline entry", async () => {
  vi.useFakeTimers();
  vi.stubGlobal("fetch", vi.fn(async () => Response.json({data:{
    timeline: [], shipment: {carrier:"shippit", tracking_number:"PPdemo", status:"in_transit"}
  }})));
  render(<OrderTimeline orderId="one" initialTimeline={[]} />);
  await act(() => vi.advanceTimersByTimeAsync(6000));
  expect(screen.getByText(/Status: In transit/)).toBeTruthy();
  expect(screen.queryByText(/shippit/i)).toBeNull();
});

it("never shows a raw event code as a step label", async () => {
  const { shortLabelFor } = await import("@/components/OrderTimeline");
  expect(shortLabelFor("return_rejected", "return_rejected")).toBe("Return declined");
  expect(shortLabelFor("shipment_delivered", "Package delivered.")).toBe("Package delivered");
});

it("the shopper's own return request isn't announced twice", async () => {
  const { announceEvent } = await import("@/components/OrderTimeline");
  expect(announceEvent("return_requested")).toBe(false);
  expect(announceEvent("return_approved")).toBe(true);
  expect(announceEvent("shipment_delivered")).toBe(true);
});
