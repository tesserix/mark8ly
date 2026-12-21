import { describe, it, expect, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";

vi.mock("@/app/(admin)/settings/shipping/delivery-actions", () => ({
  setShippingMode: vi.fn(),
  saveDeliveryOptions: vi.fn(),
  createCourier: vi.fn(),
  updateCourier: vi.fn(),
  deleteCourier: vi.fn(),
}));
vi.mock("@/app/(admin)/settings/shipping/actions", () => ({
  removeShippingConfig: vi.fn(),
}));
vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh: vi.fn() }) }));
vi.mock("@/components/feedback/Toaster", () => ({
  useToast: () => ({ toast: { success: vi.fn(), error: vi.fn() } }),
}));

import { ShippingSettingsClient } from "./ShippingSettingsClient";

const noDelivery = { mode: "carrier", free_shipping_min: null, options: [], couriers: [] } as never;
const ownOn = {
  mode: "own",
  free_shipping_min: null,
  options: [{ id: "o1", name: "Standard", price: "60", enabled: true }],
  couriers: [],
} as never;
const wh = { id: "w1", name: "Bengaluru Warehouse" } as never;
const india = { country_code: "IN", country_name: "India", shipping_carriers: ["delhivery", "shiprocket"] } as never;

function setup(props: Partial<Parameters<typeof ShippingSettingsClient>[0]> = {}) {
  return render(
    <ShippingSettingsClient
      supported={india}
      configs={[]}
      warehouses={[]}
      warehouseEditor={<p>warehouse editor</p>}
      editable
      storeCountry="IN"
      delivery={noDelivery}
      {...props}
    />,
  );
}

const cards = () =>
  screen.getAllByRole("button", { pressed: false }).concat(screen.queryAllByRole("button", { pressed: true }));

describe("guided shipping setup", () => {
  it("starts at Ships from and needs a warehouse before Next", () => {
    setup();
    expect(screen.getByText("warehouse editor")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Next" })).toBeDisabled();
  });

  it("offers India only Delhivery and Your own courier", () => {
    setup({ warehouses: [wh] });
    const names = cards().map((b) => b.textContent ?? "");
    expect(names.some((n) => n.includes("Delhivery"))).toBe(true);
    expect(names.some((n) => n.includes("Your own courier"))).toBe(true);
    expect(screen.queryByText(/Shiprocket/)).toBeNull();
    expect(screen.queryByText(/Easyship/)).toBeNull();
    expect(screen.queryByText(/Mark8ly shipping/)).toBeNull();
  });

  it("needs a courier picked, then shows only the chosen couriers to connect", () => {
    setup({ warehouses: [wh] });
    const next = screen.getByRole("button", { name: "Next" });
    expect(next).toBeDisabled();
    fireEvent.click(screen.getByRole("button", { name: /Delhivery/ }));
    expect(next).toBeEnabled();
    fireEvent.click(next);
    expect(screen.getByRole("heading", { name: "Delhivery" })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Your own courier" })).toBeNull();
    expect(screen.getByRole("button", { name: "Done" })).toBeDisabled();
  });

  it("shows Shippit only for the Australian pilot store", () => {
    setup({
      supported: { country_code: "AU", country_name: "Australia", shipping_carriers: ["shippit", "shipengine"], shippit_manual_setup: true } as never,
      storeCountry: "AU",
      warehouses: [wh],
    });
    expect(screen.getByRole("button", { name: /Shippit/ })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /ShipStation/ })).toBeInTheDocument();
  });

  it("keeps a connected carrier visible after its country stops offering it", () => {
    setup({ warehouses: [wh], configs: [{ provider: "easyship", enabled: true, mode: "test" } as never] });
    expect(screen.getByText("Easyship")).toBeInTheDocument();
  });
});

describe("shipping summary", () => {
  it("shows the warehouse and couriers in use once set up, each with Edit", () => {
    setup({ warehouses: [wh], delivery: ownOn, configs: [{ provider: "delhivery", enabled: true, mode: "live" } as never] });
    const summary = screen.getByRole("region", { name: "Shipping summary" });
    expect(summary).toHaveTextContent("Bengaluru Warehouse");
    expect(summary).toHaveTextContent("Delhivery");
    expect(summary).toHaveTextContent("Your own courier");
    expect(summary).toHaveTextContent("1 option on");
    fireEvent.click(screen.getByRole("button", { name: "Edit Delhivery" }));
    expect(screen.getByRole("heading", { name: "Delhivery" })).toBeInTheDocument();
  });

  it("labels a paused carrier", () => {
    setup({ warehouses: [wh], delivery: ownOn, configs: [{ provider: "delhivery", enabled: false, mode: "live" } as never] });
    expect(screen.getByRole("region", { name: "Shipping summary" })).toHaveTextContent("Paused");
  });
});

it("manual delivery shows only the own-delivery settings", () => {
  setup({
    supported: { country_code: "AU", country_name: "Australia", shipping_carriers: ["shipengine"], manual_delivery: true } as never,
    storeCountry: "AU",
    delivery: { ...(noDelivery as object), manual_delivery: true } as never,
  });
  expect(screen.queryByText("ShipStation")).toBeNull();
  expect(screen.getByText(/add tracking to each order/)).toBeInTheDocument();
});
