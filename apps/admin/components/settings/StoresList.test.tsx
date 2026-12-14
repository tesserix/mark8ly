import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

const checkStoreSlug = vi.fn();
vi.mock("@/app/(admin)/settings/stores/actions", () => ({
  checkStoreSlug: (...a: unknown[]) => checkStoreSlug(...a),
  createNewStore: vi.fn(),
  switchToStore: vi.fn(),
}));
vi.mock("@/components/feedback/Toaster", () => ({ useToast: () => ({ toast: vi.fn() }) }));

import { StoresList } from "./StoresList";

beforeEach(() => checkStoreSlug.mockReset());

describe("StoresList add-store slug", () => {
  // *admin.<base> routes to the admin app, so the storefront would be unreachable.
  it("refuses a store URL ending in admin without asking the server", async () => {
    const user = userEvent.setup();
    render(<StoresList stores={[]} currentStoreId="" canAddStore countries={[]} currencies={[]} />);
    await user.click(screen.getByRole("button", { name: /add store/i }));
    const slug = document.getElementById("new-store-slug") as HTMLInputElement;
    await user.type(slug, "sysadmin");
    await user.tab();
    expect(await screen.findByText(`Store URLs can't end in "admin"`)).toBeInTheDocument();
    await new Promise((r) => setTimeout(r, 400));
    expect(checkStoreSlug).not.toHaveBeenCalled();
  });

  it("still checks an ordinary store URL with the server", async () => {
    checkStoreSlug.mockResolvedValue({ ok: true, available: true });
    const user = userEvent.setup();
    render(<StoresList stores={[]} currentStoreId="" canAddStore countries={[]} currencies={[]} />);
    await user.click(screen.getByRole("button", { name: /add store/i }));
    await user.type(document.getElementById("new-store-slug") as HTMLInputElement, "admin-shop");
    await waitFor(() => expect(checkStoreSlug).toHaveBeenCalledWith("admin-shop"));
  });

  // The plan's store limit is reached: offer nothing the server would refuse.
  it("hides Add store when the plan allows no more stores", () => {
    render(<StoresList stores={[]} currentStoreId="" canAddStore={false} countries={[]} currencies={[]} />);
    expect(screen.queryByRole("button", { name: /add store/i })).toBeNull();
  });
});
