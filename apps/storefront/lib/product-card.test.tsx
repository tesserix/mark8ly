// @vitest-environment jsdom
import { cleanup, fireEvent, render as mount } from "@testing-library/react";
import { afterEach } from "vitest";

import { describe, expect, it, vi } from "vitest";
import { ProductDetails } from "@/components/ProductDetails";
import { ProductCard } from "@/components/ProductCard";
import { CartProvider, useCart } from "@/components/CartProvider";
import type { StorefrontProduct } from "@/lib/api/marketplace-api";

vi.mock("@/components/personalisation/PersonalisationForm", () => ({
  PersonalisationForm: () => null,
}));

vi.mock("@/lib/api/checkout-api", () => ({
  placeCartHolds: async () => null,
  releaseCartHolds: async () => undefined,
}));
vi.mock("@/lib/toast", () => ({ toast: vi.fn() }));

afterEach(() => {
  cleanup();

  vi.unstubAllGlobals();
});

const variant = {
  id: "ivory",
  price: "85",
  currency_code: "AUD",
  in_stock: true,
  low_stock: false,
  compare_at_price: null,
  option_values: [],
};
function CartSnapshot() {
  return <output data-testid="cart">{JSON.stringify(useCart().items)}</output>;
}

function card(overrides: Partial<StorefrontProduct> = {}, detail = false) {
  const product = {
    id: "jug",
    title: "Luna",
    handle: "luna",
    media: [],
    categories: [],
    options: [],
    variants: [variant],
    price_range: { min: "85", max: "85", currency_code: "AUD" },
    has_personalisation: false,
    ...overrides,
  } as StorefrontProduct;

  vi.stubGlobal("matchMedia", () => ({
    matches: true,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  }));
  return mount(
    <CartProvider storeSlug="demo">
      {detail ? (
        <ProductDetails product={product} storeSlug="demo" />
      ) : (
        <ProductCard product={product} />
      )}
      <CartSnapshot />
    </CartProvider>,
  );
}

function render(overrides: Partial<StorefrontProduct> = {}, detail = false) {
  return card(overrides, detail).container.innerHTML;
}

describe("storefront product cards", () => {
  it("quick adds a simple product outside its detail link", () => {
    const view = card();
    const add = view.getByRole("button", { name: "Add to cart" });
    expect(add.closest("a")).toBeNull();
    fireEvent.click(add);
    expect(view.getByText("View cart").getAttribute("href")).toBe("/cart");
    fireEvent.click(
      view.getByRole("button", { name: "Increase Luna quantity" }),
    );
    expect(JSON.parse(view.getByTestId("cart").textContent!)).toMatchObject([
      { variantId: "ivory", qty: 2, priceAmount: "85" },
    ]);
    fireEvent.click(
      view.getByRole("button", { name: "Decrease Luna quantity" }),
    );
    fireEvent.click(
      view.getByRole("button", { name: "Remove Luna from cart" }),
    );
    expect(JSON.parse(view.getByTestId("cart").textContent!)).toEqual([]);
  });
  it("keeps choices and customisation on the product page", () => {
    expect(render({ options: [{ name: "Size", values: [] }] })).toContain(
      "Choose options",
    );
    expect(
      render({ variants: [variant, { ...variant, id: "blue" }] }),
    ).toContain("Choose options");
    expect(render({ has_personalisation: true })).toContain("Customise");
    expect(render({ has_personalisation: undefined })).not.toContain(
      "Add to cart",
    );
  });
  it("prompts for a size when the first variant is sold out but another is available", () => {
    const html = render(
      {
        options: [{ name: "Size", values: [] }],
        variants: [
          { ...variant, in_stock: false },
          { ...variant, id: "large" },
        ],
      },
      true,
    );
    expect(html).toContain("Choose your size");
    expect(html).not.toContain("Out of stock");
  });
  it("never offers quick add without stock", () => {
    for (const variants of [[], [{ ...variant, in_stock: false }]]) {
      const html = render({ variants });
      expect(html).toContain("Out of stock");
      expect(html).not.toContain("Add to cart");
      expect(html).toContain('href="/products/luna"');
    }
  });
});
