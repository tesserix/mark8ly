// @vitest-environment jsdom
import { cleanup, fireEvent, render, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { ProductDetails } from "@/components/ProductDetails";
import { CartProvider } from "@/components/CartProvider";
import { CustomerAuthProvider } from "@/components/CustomerAuthProvider";
import type { StorefrontProduct } from "@/lib/api/marketplace-api";

vi.mock("@/components/personalisation/PersonalisationForm", () => ({ PersonalisationForm: () => null }));
vi.mock("@/lib/api/checkout-api", () => ({
  placeCartHolds: async () => null,
  releaseCartHolds: async () => undefined,
}));
vi.mock("@/lib/toast", () => ({ toast: vi.fn() }));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const base = {
  id: "v-l",
  price: "40",
  currency_code: "AUD",
  in_stock: false,
  low_stock: false,
  compare_at_price: null,
  option_values: [{ option_name: "Size", value: "L" }],
};

function mount(variants: (typeof base)[], email: string | null = null) {
  const product = {
    id: "shirt",
    title: "Linen Shirt",
    handle: "linen-shirt",
    media: [],
    categories: [],
    options: variants.length > 1 ? [{ name: "Size", values: [{ value: "M" }, { value: "L" }] }] : [],
    variants,
    price_range: { min: "40", max: "40", currency_code: "AUD" },
  } as unknown as StorefrontProduct;
  vi.stubGlobal("matchMedia", () => ({ matches: true, addEventListener: vi.fn(), removeEventListener: vi.fn() }));
  return render(
    <CustomerAuthProvider value={{ isAuthenticated: !!email, displayName: null, email, loginUrl: "#", logoutUrl: "#" }}>
      <CartProvider storeSlug="demo">
        <ProductDetails product={product} storeSlug="demo" />
      </CartProvider>
    </CustomerAuthProvider>,
  );
}

describe("notify me when it's back", () => {
  it("shows only while the chosen variant is sold out", () => {
    expect(mount([{ ...base, in_stock: true }]).queryByLabelText("Get an email when it's back")).toBeNull();
    cleanup();

    const view = mount([
      { ...base, id: "v-m", in_stock: true, option_values: [{ option_name: "Size", value: "M" }] },
      base,
    ]);
    expect(view.queryByLabelText("Get an email when it's back")).toBeNull();
    fireEvent.click(view.getByRole("button", { name: "Size L, out of stock" }));
    expect(view.getByLabelText("Get an email when it's back")).toBeTruthy();
    fireEvent.click(view.getByRole("button", { name: "Size M" }));
    expect(view.queryByLabelText("Get an email when it's back")).toBeNull();
  });

  it("sends the email and variant, then confirms inline", async () => {
    const fetchMock = vi.fn(async () => Response.json({ subscribed: true }));
    vi.stubGlobal("fetch", fetchMock);
    const view = mount([base], "member@example.com");

    const input = view.getByLabelText("Get an email when it's back") as HTMLInputElement;
    expect(input.value).toBe("member@example.com");
    fireEvent.change(input, { target: { value: "shopper@example.com" } });
    fireEvent.click(view.getByRole("button", { name: "Notify me" }));

    await waitFor(() => expect(view.getByText("We'll email you at shopper@example.com when it's back.")).toBeTruthy());
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/products/linen-shirt/notify-me",
      expect.objectContaining({ method: "POST", body: JSON.stringify({ email: "shopper@example.com", variant_id: "v-l" }) }),
    );
  });

  it("shows a plain error, never a status code", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => Response.json({ error: "notify_me_refused", message: "Enter a valid email address." }, { status: 400 })));
    const view = mount([base]);
    fireEvent.change(view.getByLabelText("Get an email when it's back"), { target: { value: "nope" } });
    fireEvent.click(view.getByRole("button", { name: "Notify me" }));
    await waitFor(() => expect(view.getByText("Enter a valid email address.")).toBeTruthy());
    cleanup();

    vi.stubGlobal("fetch", vi.fn(async () => Response.json({ error: "internal", message: "internal server error 500" }, { status: 500 })));
    const again = mount([base]);
    fireEvent.change(again.getByLabelText("Get an email when it's back"), { target: { value: "a@example.com" } });
    fireEvent.click(again.getByRole("button", { name: "Notify me" }));
    await waitFor(() => expect(again.getByText("We couldn't save that. Please try again.")).toBeTruthy());
    expect(again.container.innerHTML).not.toContain("500");
  });
});
