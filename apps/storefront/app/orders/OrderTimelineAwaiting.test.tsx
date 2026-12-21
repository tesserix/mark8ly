// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { OrderTimeline } from "@/components/OrderTimeline";

afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

const placed = { kind: "order_placed", description: "Order placed", occurred_at: "2026-12-22T00:10:00Z" } as never;
const paid = { kind: "payment_recorded", description: "Payment received", occurred_at: "2026-12-22T00:11:00Z" } as never;

it("ends an unpaid order on Awaiting payment", () => {
  vi.stubGlobal("fetch", vi.fn(async () => Response.json({ data: { timeline: [placed] } })));
  render(<OrderTimeline orderId="o1" initialTimeline={[placed]} awaitingPayment />);
  expect(screen.getAllByText(/Awaiting payment/).length).toBeGreaterThan(0);
  expect(screen.getByText(/Latest: Awaiting payment/)).toBeTruthy();
});

it("drops Awaiting payment once payment is recorded or when the order is paid", () => {
  vi.stubGlobal("fetch", vi.fn(async () => Response.json({ data: { timeline: [placed, paid] } })));
  render(<OrderTimeline orderId="o1" initialTimeline={[placed, paid]} awaitingPayment />);
  expect(screen.queryByText(/Awaiting payment/)).toBeNull();
  cleanup();
  render(<OrderTimeline orderId="o1" initialTimeline={[placed]} />);
  expect(screen.queryByText(/Awaiting payment/)).toBeNull();
});
