import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import type { ChangeEvent, ReactNode } from "react";

// Render the admin Select as a native one so the test can drive it.
vi.mock("@tesserix/web", () => ({
  Select: ({ value, onValueChange, children }: { value: string; onValueChange: (v: string) => void; children: ReactNode }) => (
    <select aria-label="easyship-type" value={value} onChange={(e: ChangeEvent<HTMLSelectElement>) => onValueChange(e.target.value)}>
      {children}
    </select>
  ),
  SelectTrigger: () => null,
  SelectValue: () => null,
  SelectContent: ({ children }: { children: ReactNode }) => <>{children}</>,
  SelectItem: ({ value, children }: { value: string; children: ReactNode }) => <option value={value}>{children}</option>,
}));

import type { AdminCategory } from "@/lib/api/marketplace-api";

const renameCategory = vi.fn();
const deleteCategory = vi.fn();
vi.mock("@/app/(admin)/products/category-actions", () => ({
  renameCategory: (...a: unknown[]) => renameCategory(...a),
  deleteCategory: (...a: unknown[]) => deleteCategory(...a),
  setCategoryFeatured: vi.fn(),
  setCategoryEasyshipType: (...a: unknown[]) => setCategoryEasyshipType(...a),
}));
const setCategoryEasyshipType = vi.fn();
const toastError = vi.fn();
vi.mock("@/components/feedback/Toaster", () => ({
  useToast: () => ({ toast: { success: vi.fn(), error: toastError, info: vi.fn() } }),
}));

import { CategoriesFeaturedManager } from "./CategoriesFeaturedManager";

const car = { id: "c1", name: "car", slug: "car", featured: false } as AdminCategory;

describe("CategoriesFeaturedManager rename", () => {
  beforeEach(() => {
    renameCategory.mockReset();
    toastError.mockReset();
  });

  it("renames on Enter and keeps the slug", async () => {
    renameCategory.mockResolvedValue({ ok: true });
    render(<CategoriesFeaturedManager storeId="s1" categories={[car]} />);
    await userEvent.click(screen.getByRole("button", { name: "Rename car" }));
    const input = screen.getByLabelText("New name for car");
    await userEvent.clear(input);
    await userEvent.type(input, "Car designs{Enter}");

    await waitFor(() => expect(renameCategory).toHaveBeenCalledWith("s1", "c1", "Car designs"));
    expect(screen.getByText("Car designs")).toBeInTheDocument();
    expect(screen.getByText("car")).toBeInTheDocument(); // slug column unchanged
  });

  it("puts the old name back when the save fails", async () => {
    renameCategory.mockResolvedValue({ ok: false, error: "nope" });
    render(<CategoriesFeaturedManager storeId="s1" categories={[car]} />);
    await userEvent.click(screen.getByRole("button", { name: "Rename car" }));
    const input = screen.getByLabelText("New name for car");
    await userEvent.clear(input);
    await userEvent.type(input, "Cars{Enter}");

    await waitFor(() => expect(toastError).toHaveBeenCalled());
    expect(screen.queryByText("Cars")).not.toBeInTheDocument();
  });
});

describe("CategoriesFeaturedManager delete", () => {
  beforeEach(() => {
    deleteCategory.mockReset();
    toastError.mockReset();
  });

  it("asks before deleting, then removes the row", async () => {
    deleteCategory.mockResolvedValue({ ok: true });
    render(<CategoriesFeaturedManager storeId="s1" categories={[car]} />);
    await userEvent.click(screen.getByRole("button", { name: "Delete car" }));
    expect(deleteCategory).not.toHaveBeenCalled();

    await userEvent.click(screen.getByRole("button", { name: "Confirm delete car" }));
    await waitFor(() => expect(deleteCategory).toHaveBeenCalledWith("s1", "c1"));
    await waitFor(() => expect(screen.queryByText("car")).not.toBeInTheDocument());
  });

  it("cancel keeps the category", async () => {
    render(<CategoriesFeaturedManager storeId="s1" categories={[car]} />);
    await userEvent.click(screen.getByRole("button", { name: "Delete car" }));
    await userEvent.click(screen.getByRole("button", { name: "Keep car" }));
    expect(deleteCategory).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "Delete car" })).toBeInTheDocument();
  });

  it("keeps the row and explains when products still use it", async () => {
    deleteCategory.mockResolvedValue({
      ok: false,
      error: "3 products are still in this category. Move them to another category first.",
    });
    render(<CategoriesFeaturedManager storeId="s1" categories={[car]} />);
    await userEvent.click(screen.getByRole("button", { name: "Delete car" }));
    await userEvent.click(screen.getByRole("button", { name: "Confirm delete car" }));

    await waitFor(() =>
      expect(toastError).toHaveBeenCalledWith(
        "Couldn't delete",
        "3 products are still in this category. Move them to another category first.",
      ),
    );
    expect(screen.getByText("car", { selector: "span" })).toBeInTheDocument();
  });
});

describe("CategoriesFeaturedManager Easyship item type", () => {
  it("is hidden unless the store ships with Easyship", () => {
    render(<CategoriesFeaturedManager storeId="s1" categories={[car]} />);
    expect(screen.queryByLabelText("easyship-type")).toBeNull();
  });

  it("saves the chosen type, defaulting to not set", async () => {
    setCategoryEasyshipType.mockResolvedValue({ ok: true });
    render(<CategoriesFeaturedManager storeId="s1" categories={[car]} showEasyshipType />);
    const select = screen.getByLabelText("easyship-type") as HTMLSelectElement;
    expect(select.value).toBe("__default__");
    await userEvent.selectOptions(select, "crafts");
    await waitFor(() => expect(setCategoryEasyshipType).toHaveBeenCalledWith("s1", "c1", "crafts"));
    expect(select.value).toBe("crafts");
    await userEvent.selectOptions(select, "__default__");
    await waitFor(() => expect(setCategoryEasyshipType).toHaveBeenCalledWith("s1", "c1", ""));
  });
});
