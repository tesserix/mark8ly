import { describe, it, expect, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

const refundOrderAction = vi.fn();
const cancelOrderAction = vi.fn();
vi.mock("@/app/(admin)/orders/[id]/actions", () => ({
  cancelOrderAction: (...a: unknown[]) => cancelOrderAction(...a),
  confirmOrderAction: vi.fn(),
  fulfillOrderAction: vi.fn(),
  refundOrderAction: (...a: unknown[]) => refundOrderAction(...a),
}));
vi.mock("@/app/(admin)/orders/[id]/shipping-actions", () => ({
  getShipmentAction: vi.fn(),
}));
vi.mock("@/components/feedback/Toaster", () => ({
  useToast: () => ({ toast: { success: vi.fn(), error: vi.fn(), warning: vi.fn() } }),
}));
// Radix Select stand-in for JSDOM, as MarkShippedPanel.test does.
vi.mock("@tesserix/web", () => ({
  Select: ({ value, onValueChange, children }: { value: string; onValueChange: (v: string) => void; children: React.ReactNode }) => (
    <select aria-label="Mark order as" value={value} onChange={(e) => onValueChange(e.target.value)}>
      {children}
    </select>
  ),
  SelectTrigger: ({ children }: { children: React.ReactNode }) => <>{children}</>,
  SelectValue: () => null,
  SelectContent: ({ children }: { children: React.ReactNode }) => <>{children}</>,
  SelectItem: ({ value, children }: { value: string; children: React.ReactNode }) => <option value={value}>{children}</option>,
}));

import { OrderActionsBar } from "./OrderActionsBar";
import type { AdminOrder } from "@/lib/api/marketplace-api";

const order = {
  id: "ord-1",
  store_id: "store-1",
  status: "confirmed",
  payment_status: "paid",
  channel: "online",
  grand_total: "31.93",
  refunded_amount: "0",
  currency_code: "AUD",
  customer_email: "buyer@example.com",
} as unknown as AdminOrder;

describe("OrderActionsBar refund", () => {
  it("shows the provider's refusal instead of silently resetting the form", async () => {
    refundOrderAction.mockResolvedValue({ ok: false, error: { message: "PayPal refused the refund" } });
    const user = userEvent.setup();
    render(<OrderActionsBar order={order} />);

    await user.click(screen.getByRole("button", { name: /issue refund/i }));
    await user.selectOptions(screen.getByLabelText("Mark order as"), "refunded");
    await user.click(screen.getByRole("button", { name: /^review$/i }));
    await user.click(screen.getByRole("button", { name: /confirm refund/i }));

    expect(await screen.findByText("PayPal refused the refund")).toBeInTheDocument();
  });
});

describe("OrderActionsBar cancel", () => {
  it("shows why the cancel failed instead of silently resetting the form", async () => {
    cancelOrderAction.mockResolvedValue({ ok: false, error: { message: "Order already shipped" } });
    const user = userEvent.setup();
    render(<OrderActionsBar order={order} />);

    await user.click(screen.getByRole("button", { name: /cancel order/i }));
    await user.type(screen.getByPlaceholderText(/customer requested cancellation/i), "buyer asked");
    await user.click(screen.getByRole("button", { name: /^review$/i }));
    await user.click(screen.getAllByRole("button", { name: /cancel order/i }).at(-1)!);

    expect(await screen.findByText("Order already shipped")).toBeInTheDocument();
  });
});
