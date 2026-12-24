import { describe, it, expect, vi } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";

vi.mock("@/app/(admin)/products/category-actions", () => ({ createCategoryInline: vi.fn() }));
vi.mock("@/components/feedback/Toaster", () => ({ useToast: () => ({ toast: vi.fn() }) }));

import { ProductCategoriesPicker } from "./ProductCategoriesPicker";

const cat = { id: "c1", name: "Candles", slug: "candles", is_active: true } as never;

describe("ProductCategoriesPicker", () => {
  it("Enter adds the matching category and does not submit the form", () => {
    const onChange = vi.fn();
    const onSubmit = vi.fn((e: { preventDefault(): void }) => e.preventDefault());
    render(
      <form onSubmit={onSubmit}>
        <ProductCategoriesPicker allCategories={[cat]} selectedIds={[]} onChange={onChange} />
      </form>,
    );
    const input = screen.getByLabelText("Add category");
    fireEvent.change(input, { target: { value: "Cand" } });
    fireEvent.keyDown(input, { key: "Enter" });
    expect(onChange).toHaveBeenCalledWith(["c1"]);
    expect(onSubmit).not.toHaveBeenCalled();
  });
});
