import { describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";

import type { SetupChecklist as SetupChecklistData } from "@/lib/api/marketplace-api";

vi.mock("@/lib/hooks/useSetupProgress", () => ({
  useSetupProgress: (_storeId: string, initial: unknown) => initial,
}));

// Only "has_product" has a recorded video in this test.
vi.mock("@repo/ui/howto", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@repo/ui/howto")>();
  const recorded = actual.HOW_TO_VIDEOS.filter((v) => v.id === "add-product").map((v) => ({ ...v, recorded: true }));
  return {
    ...actual,
    videoFor: (p: string) => recorded.find((v) => v.placements.includes(p as never)),
    videoForChecklistKey: (k: string) => recorded.find((v) => v.checklistKeys.includes(k)),
  };
});

import { SetupChecklist } from "./SetupChecklist";

const nothingDone = {
  has_store: true,
  has_brand_assets: false,
  has_product: false,
  has_storefront_theme: false,
  has_payment_provider: false,
  has_shipping_carrier: false,
  has_return_policy: false,
  has_custom_domain: false,
  has_first_order: false,
} as SetupChecklistData;

describe("SetupChecklist watch-how links", () => {
  it("shows the link on a step with a recorded video and not on one without", () => {
    render(<SetupChecklist checklist={nothingDone} storeId="s1" />);
    const productStep = screen.getByRole("link", { name: "Add your first product" }).closest("li")!;
    const paymentStep = screen.getByRole("link", { name: "Set up a payment gateway" }).closest("li")!;
    expect(within(productStep).getByRole("button", { name: /Watch how · 1 min/ })).toBeInTheDocument();
    expect(within(paymentStep).queryByRole("button", { name: /Watch how/ })).toBeNull();
  });
});
