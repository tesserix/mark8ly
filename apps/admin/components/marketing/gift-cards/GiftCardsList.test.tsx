import { describe, it, expect, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import type { AdminGiftCard } from "@/lib/api/marketplace-api";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn() }),
  useSearchParams: () => new URLSearchParams(),
}));

import { GiftCardsList } from "./GiftCardsList";

function card(code_display: string): AdminGiftCard {
  return {
    id: "gc-1",
    code: code_display,
    code_display,
    initial_balance: "50",
    current_balance: "50",
    currency_code: "AUD",
    status: "active",
    created_at: "2026-12-01T00:00:00Z",
    purchased_via_storefront: false,
  } as AdminGiftCard;
}

describe("GiftCardsList", () => {
  it("offers copy for a full code", () => {
    render(<GiftCardsList giftCards={[card("ABCD-EFGH-JKLM-NPQR-STUV-WXYZ-23")]} />);
    expect(screen.getByRole("button", { name: /copy/i })).toBeTruthy();
  });

  // The API masks codes for viewers; copying "••••-••••-YZ23" is useless.
  it("shows a masked code without a copy button", () => {
    render(<GiftCardsList giftCards={[card("••••-••••-YZ23")]} />);
    expect(screen.getByText("••••-••••-YZ23")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /copy/i })).toBeNull();
  });
});
