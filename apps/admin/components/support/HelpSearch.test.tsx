import { describe, it, expect, vi } from "vitest";
import { render, screen, fireEvent, act } from "@testing-library/react";

const push = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ push }) }));

import { HelpSearch } from "./HelpSearch";

const articles = [
  { slug: "payments", title: "Setting Up Payments", category: "Store Setup", excerpt: "", searchText: "connect stripe or razorpay in settings" },
  { slug: "shipping", title: "Configuring Shipping", category: "Store Setup", excerpt: "", searchText: "delhivery and shipstation" },
];

// F77: "razorpay" found nothing although the Payments article covers it.
describe("HelpSearch", () => {
  it("matches words in the article body, and Enter opens the top result", () => {
    vi.useFakeTimers();
    render(<HelpSearch articles={articles} />);
    const box = screen.getByRole("combobox", { name: "Search help articles" });
    fireEvent.change(box, { target: { value: "Razorpay" } });
    act(() => vi.advanceTimersByTime(350));
    expect(screen.getByText("Setting Up Payments")).toBeInTheDocument();
    expect(screen.queryByText("Configuring Shipping")).toBeNull();
    fireEvent.keyDown(box, { key: "Enter" });
    expect(push).toHaveBeenCalledWith("/support/help/payments");
    vi.useRealTimers();
  });
});
