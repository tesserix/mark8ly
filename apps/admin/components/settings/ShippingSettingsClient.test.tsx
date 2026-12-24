import { describe, it, expect, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";

vi.mock("@/app/(admin)/settings/shipping/delivery-actions", () => ({
  setShippingMode: vi.fn(),
  saveDeliveryOptions: vi.fn(),
  createCourier: vi.fn(),
  updateCourier: vi.fn(),
  deleteCourier: vi.fn(),
}));
const { saveShippingConfig } = vi.hoisted(() => ({ saveShippingConfig: vi.fn() }));
vi.mock("@/app/(admin)/settings/shipping/actions", () => ({
  removeShippingConfig: vi.fn(),
  saveShippingConfig,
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

/** Setup opens at Ships from; most tests start at Couriers. */
function toCouriers() {
  fireEvent.click(screen.getByRole("button", { name: "Next" }));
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
    toCouriers();
    const names = cards().map((b) => b.textContent ?? "");
    expect(names.some((n) => n.includes("Delhivery"))).toBe(true);
    expect(names.some((n) => n.includes("Your own courier"))).toBe(true);
    expect(screen.queryByText(/Shiprocket/)).toBeNull();
    expect(screen.queryByText(/Easyship/)).toBeNull();
    expect(screen.queryByText(/Mark8ly shipping/)).toBeNull();
  });

  it("needs a courier picked, then shows only the chosen couriers to connect", () => {
    setup({ warehouses: [wh] });
    toCouriers();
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
    toCouriers();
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

describe("closed courier cards", () => {
  const station = {
    provider: "shipengine", enabled: true, mode: "test", api_key: "TEST_••••3f2a",
    warehouse_id: "w1", handling_fee: "0", free_shipping_threshold: "0", shipstation: { carriers: 2, warehouse: "matched" },
  } as never;
  const us = { country_code: "US", country_name: "United States", shipping_carriers: ["shipengine"] } as never;

  it("reads warehouse · key · fact once connected, and Delhivery has no Test connection", () => {
    setup({ warehouses: [wh], delivery: ownOn, configs: [{ provider: "delhivery", enabled: true, mode: "live", api_key: "••••7c1e", warehouse_id: "w1", auto_schedule_pickup: true } as never] });
    fireEvent.click(screen.getByRole("button", { name: "Edit Delhivery" }));
    expect(screen.getByText("Bengaluru Warehouse · ••••7c1e · Pickups booked automatically")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Test connection" })).toBeNull();
  });

  it("tests a saved ShipStation key without saving, and reports no carriers as a failure", async () => {
    saveShippingConfig.mockResolvedValueOnce({ ok: true, shipstation: { carriers: 0, warehouse: "matched" } });
    setup({ supported: us, storeCountry: "US", warehouses: [wh], delivery: ownOn, configs: [station] });
    fireEvent.click(screen.getByRole("button", { name: "Edit ShipStation" }));
    expect(screen.getByText("Bengaluru Warehouse · TEST_••••3f2a · 2 carriers ready")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Test connection" }));
    await waitFor(() => expect(screen.getByRole("alert")).toHaveTextContent(/no carriers ready/));
    expect(saveShippingConfig).toHaveBeenCalledWith("shipengine", expect.objectContaining({ check_shipstation: true, api_key: "" }));
  });
});

describe("Ships from navigation", () => {
  it("starts setup at Ships from even when a warehouse exists", () => {
    setup({ warehouses: [wh] });
    expect(screen.getByRole("listitem", { current: "step" })).toHaveTextContent("1. Ships from");
    expect(screen.getByText("warehouse editor")).toBeInTheDocument();
  });

  it("opens Ships from for a #warehouses link even when shipping is set up", () => {
    window.location.hash = "#warehouses";
    setup({ warehouses: [wh], delivery: ownOn, configs: [{ provider: "delhivery", enabled: true, mode: "live" } as never] });
    expect(screen.getByText("warehouse editor")).toBeInTheDocument();
    window.location.hash = "";
  });

  it("Change in a courier panel goes back to Ships from", () => {
    setup({ warehouses: [{ ...(wh as object), line1: "1 Example St", city: "Pune" } as never], delivery: ownOn, configs: [{ provider: "delhivery", enabled: true, mode: "live" } as never] });
    fireEvent.click(screen.getByRole("button", { name: "Edit Delhivery" }));
    fireEvent.click(screen.getByRole("button", { name: "Edit" }));
    fireEvent.click(screen.getByRole("button", { name: "Change" }));
    expect(screen.getByText("warehouse editor")).toBeInTheDocument();
  });
});
