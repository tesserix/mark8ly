import { describe, it, expect, vi } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";

vi.mock("@/components/feedback/Toaster", () => ({
  useToast: () => ({ toast: { error: vi.fn(), info: vi.fn(), success: vi.fn(), warning: vi.fn() } }),
}));

import { MemberDetailPanel } from "./MemberDetailPanel";

const member = {
  id: "m1",
  customer_email: "buyer@example.com",
  customer_name: null,
  points_balance: 999,
  lifetime_points: 999,
  tier: "",
  referral_code: "REF",
  enrolled_at: "2026-12-22T00:00:00Z",
};

// F71: debiting more than the balance said "Failed… Please try again",
// which can never succeed. Say why, and don't call the API.
describe("MemberDetailPanel adjust points", () => {
  it("refuses a debit larger than the balance with the real reason", () => {
    const onAdjust = vi.fn();
    render(<MemberDetailPanel member={member} transactions={[]} editable onAdjust={onAdjust} />);
    fireEvent.change(screen.getByPlaceholderText("e.g. 100 or -50"), { target: { value: "-2000" } });
    fireEvent.change(screen.getByPlaceholderText("e.g. Customer support goodwill"), { target: { value: "test" } });
    fireEvent.click(screen.getByRole("button", { name: "Adjust points" }));
    expect(screen.getByText(/has 999 points, so you can debit at most that/)).toBeInTheDocument();
    expect(onAdjust).not.toHaveBeenCalled();
  });
});
