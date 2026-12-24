import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import { OrderTotalsCard } from "./OrderTotalsCard";
import type { AdminOrder } from "@/lib/api/marketplace-api";

const order = (over: Partial<AdminOrder>) =>
  ({
    subtotal: "1499.00",
    shipping_total: "50.00",
    tax_total: "74.45",
    discount_total: "10.00",
    grand_total: "1563.45",
    refunded_amount: "0.00",
    currency_code: "INR",
    ...over,
  }) as AdminOrder;

describe("OrderTotalsCard", () => {
  it("shows what a gift card paid so the lines add up to the grand total", () => {
    render(<OrderTotalsCard order={order({ gift_card_total: "50.00" })} />);
    expect(screen.getByText("Paid by gift card")).toBeInTheDocument();
    expect(screen.getByText(/− ₹50\.00/)).toBeInTheDocument();
  });

  it("hides the gift card line when none was used", () => {
    render(<OrderTotalsCard order={order({ gift_card_total: "0.00", grand_total: "1613.45" })} />);
    expect(screen.queryByText("Paid by gift card")).toBeNull();
  });

  it("an inclusive order shows Includes GST under the grand total, not a Tax row (F153)", () => {
    render(
      <OrderTotalsCard
        order={order({ currency_code: "AUD", tax_inclusive: true, tax_total: "7.27", grand_total: "79.90", discount_total: "0" })}
      />,
    );
    expect(screen.queryByText("Tax")).toBeNull();
    const note = screen.getByText("Includes GST");
    const grand = screen.getByText("Grand total");
    expect(grand.compareDocumentPosition(note) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(screen.getByText(/7\.27/)).toBeInTheDocument();
  });

  it("an exclusive order keeps its Tax row", () => {
    render(<OrderTotalsCard order={order({})} />);
    expect(screen.getByText("Tax")).toBeInTheDocument();
    expect(screen.queryByText(/^Includes/)).toBeNull();
  });

  it("keeps Grand total as the original and adds Net paid after a refund", () => {
    render(<OrderTotalsCard order={order({ currency_code: "AUD", grand_total: "41.67", refunded_amount: "10.00" })} />);
    expect(screen.getByText("Net paid")).toBeInTheDocument();
    expect(screen.getByText("A$31.67")).toBeInTheDocument();
    expect(screen.getByText("A$41.67")).toBeInTheDocument();
  });

  it("shows no Net paid line when nothing was refunded", () => {
    render(<OrderTotalsCard order={order({})} />);
    expect(screen.queryByText("Net paid")).toBeNull();
  });
});
