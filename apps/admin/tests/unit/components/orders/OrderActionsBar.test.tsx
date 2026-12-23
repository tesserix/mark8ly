import { describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";

vi.mock("@/app/(admin)/orders/[id]/actions", () => ({}));
vi.mock("@/app/(admin)/orders/[id]/shipping-actions", () => ({ getShipmentAction: vi.fn() }));
vi.mock("@/components/feedback/Toaster", () => ({ useToast: () => ({ success: vi.fn(), error: vi.fn() }) }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh: vi.fn() }) }));

import { OrderActionsBar } from "@/components/orders/OrderActionsBar";
import type { AdminOrder } from "@/lib/api/marketplace-api";

function order(channel: AdminOrder["channel"]): AdminOrder {
  return {
    id: "o1", tenant_id: "t", store_id: "s", order_number: "M-1", idempotency_key: "k",
    customer_email: "", status: "fulfilled", payment_status: "paid", fulfillment_status: "fulfilled",
    subtotal: "25", shipping_total: "0", tax_total: "3", discount_total: "0", grand_total: "28",
    refunded_amount: "0", currency_code: "AUD", channel, items: [], addresses: [],
    placed_at: "2026-11-15T00:00:00Z", created_at: "2026-11-15T00:00:00Z", updated_at: "2026-11-15T00:00:00Z",
  } as AdminOrder;
}

describe("OrderActionsBar refunds", () => {
  it("offers a refund on a paid online order", () => {
    render(<OrderActionsBar order={order("online")} shipmentStatus={null} />);
    expect(screen.getByRole("button", { name: /issue refund/i })).toBeInTheDocument();
  });

  // Paid on the shop's own terminal or in cash: there is no provider payment to refund.
  it("does not offer a provider refund on an in-store sale", () => {
    render(<OrderActionsBar order={order("in_store")} shipmentStatus={null} />);
    expect(screen.queryByRole("button", { name: /issue refund/i })).not.toBeInTheDocument();
  });
});

describe("OrderActionsBar for staff", () => {
  it("hides cancel and refund but keeps confirm", () => {
    const pending = { ...order("online"), status: "pending" } as AdminOrder;
    render(<OrderActionsBar order={pending} shipmentStatus={null} moneyActions={false} />);
    expect(screen.getByRole("button", { name: /confirm order/i })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /cancel order/i })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /issue refund/i })).not.toBeInTheDocument();
  });
});

describe("OrderActionsBar fully refunded note", () => {
  const refunded = (channel: AdminOrder["channel"]) => ({ ...order(channel), payment_status: "refunded" as const });

  it("tells an online merchant to cancel to restock", () => {
    render(<OrderActionsBar order={refunded("online")} shipmentStatus={null} />);
    expect(screen.getByText(/cancel the order to close it out/i)).toBeInTheDocument();
  });

  // The outside refund already put back what the seller chose; cancelling would not.
  it("does not tell an in-store seller to cancel to restock", () => {
    render(<OrderActionsBar order={refunded("in_store")} shipmentStatus={null} />);
    expect(screen.queryByText(/cancel the order/i)).not.toBeInTheDocument();
    expect(screen.getByText(/put back in stock when the refund was recorded/i)).toBeInTheDocument();
  });
});

describe("OrderActionsBar after shipping", () => {
  const confirmed = (fulfillment: AdminOrder["fulfillment_status"]) =>
    ({ ...order("online"), status: "confirmed", fulfillment_status: fulfillment }) as AdminOrder;

  it("offers Mark fulfilled on a confirmed order that hasn't shipped", () => {
    render(<OrderActionsBar order={confirmed("unfulfilled")} shipmentStatus={null} />);
    expect(screen.getByRole("button", { name: /mark fulfilled/i })).toBeInTheDocument();
  });

  // Shipping fulfils the order but leaves it "confirmed" so it can still be cancelled.
  it("does not offer Mark fulfilled once the order has shipped or been delivered", () => {
    render(<OrderActionsBar order={confirmed("fulfilled")} shipmentStatus="delivered" />);
    expect(screen.queryByRole("button", { name: /mark fulfilled/i })).not.toBeInTheDocument();
  });
});

describe("OrderActionsBar on a cancelled, refunded order", () => {
  it("says it's done instead of asking the merchant to cancel it", () => {
    const o = { ...order("online"), status: "cancelled", payment_status: "refunded", refunded_amount: "28" } as AdminOrder;
    render(<OrderActionsBar order={o} shipmentStatus={null} />);
    expect(screen.getByText(/cancelled and fully refunded/i)).toBeInTheDocument();
    expect(screen.queryByText(/cancel the order to close it out/i)).not.toBeInTheDocument();
  });
});
