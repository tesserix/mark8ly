import { describe, it, expect, vi } from "vitest";
import { render, screen } from "@testing-library/react";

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

describe("ShippingSettingsClient", () => {
  it("shows the mode switch even when no carriers are supported", () => {
    render(
      <ShippingSettingsClient
        supported={
          {
            country_code: "ZZ",
            country_name: "Nowhere",
            shipping_carriers: [],
          } as never
        }
        configs={[]}
        warehouses={[]}
        editable
        storeCountry="ZZ"
        delivery={{
          mode: "carrier",
          free_shipping_min: null,
          options: [],
          couriers: [],
        }}
      />,
    );
    expect(screen.getByLabelText("Own delivery")).toBeInTheDocument();
    expect(
      screen.getByText(/No shipping carriers are currently available/),
    ).toBeInTheDocument();
  });
});

describe("built-in Mark8ly shipping", () => {
  const delivery = {
    mode: "own",
    free_shipping_min: null,
    options: [],
    couriers: [],
  } as const;
  for (const [country, adapter] of [
    ["AU", "shipengine"],
    ["IN", "delhivery"],
  ]) {
    it(`keeps ${country} platform shipping visible alongside merchant delivery`, () => {
      render(
        <ShippingSettingsClient
          supported={
            {
              country_code: country,
              country_name: country,
              shipping_carriers: [adapter],
            } as never
          }
          configs={[]}
          warehouses={[]}
          editable
          storeCountry={country!}
          delivery={delivery as never}
        />,
      );
      expect(
        screen.getByRole("region", { name: "Mark8ly shipping" }),
      ).toBeInTheDocument();
      expect(
        screen.getByText(/Mark8ly is finishing setup/),
      ).toBeInTheDocument();
      expect(screen.getByText("Your delivery partners")).toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: "Add courier" }),
      ).toBeInTheDocument();
    });
  }
  it("does not expose platform credentials or controls to replace them", () => {
    render(
      <ShippingSettingsClient
        supported={
          {
            country_code: "AU",
            country_name: "Australia",
            shipping_carriers: [],
          } as never
        }
        configs={[
          {
            provider: "mark8ly_shipengine",
            ownership: "platform",
            enabled: true,
            mode: "test",
            api_key: "Platform managed",
            warehouse_id: "warehouse",
          } as never,
        ]}
        warehouses={[]}
        editable
        storeCountry="AU"
      />,
    );
    const region = screen.getByRole("region", { name: "Mark8ly shipping" });
    expect(region.querySelector("button")).toBeNull();
    expect(region.querySelector("input")).toBeNull();
    expect(region.textContent).not.toContain("Platform managed");
    expect(region.textContent).toContain("Sandbox");
  });
});

it("manual_delivery hides provider credentials and the automated mode switch", () => {
  render(
    <ShippingSettingsClient
      supported={
        {
          country_code: "AU",
          country_name: "Australia",
          shipping_carriers: ["shipengine"],
          manual_delivery: true,
        } as never
      }
      configs={[]}
      warehouses={[]}
      editable
      storeCountry="AU"
      delivery={
        {
          mode: "carrier",
          manual_delivery: true,
          free_shipping_min: null,
          options: [],
          couriers: [],
        } as never
      }
    />,
  );
  expect(screen.queryByText("ShipEngine")).not.toBeInTheDocument();
  expect(screen.queryByLabelText("Mark8ly couriers")).not.toBeInTheDocument();
  expect(screen.getByText("Manual delivery")).toBeInTheDocument();
});

it("offers managed ShipEngine and manual delivery without changing the saved mode", () => {
  render(
    <ShippingSettingsClient
      supported={
        {
          country_code: "IN",
          country_name: "India",
          shipping_carriers: ["delhivery"],
        } as never
      }
      configs={[
        {
          provider: "mark8ly_mock_shipengine",
          ownership: "platform",
          enabled: true,
          simulation: true,
          mode: "test",
        } as never,
      ]}
      warehouses={[]}
      editable
      storeCountry="IN"
      delivery={
        {
          mode: "own",
          free_shipping_min: null,
          options: [],
          couriers: [],
        } as never
      }
    />,
  );
  expect(screen.getByRole("radio", { name: /^ShipEngine/ })).not.toBeChecked();
  expect(screen.getByRole("radio", { name: /Manual delivery/ })).toBeChecked();
  expect(
    screen.getByText(/Simulation · No real shipments/),
  ).toBeInTheDocument();
});

describe("Shippit visibility", () => {
  it.each([
    ["AU", true, true],
    ["AU", false, false],
    ["AU", undefined, false],
    ["IN", true, false],
  ] as const)("country %s with setup %s shows Shippit only when eligible", (country, enabled, visible) => {
    render(
      <ShippingSettingsClient
        supported={{
          country_code: country,
          country_name: country,
          shipping_carriers: ["shippit"],
          shippit_manual_setup: enabled,
        } as never}
        configs={[]}
        warehouses={[]}
        editable
        storeCountry={country}
      />,
    );
    expect(Boolean(screen.queryByText("Shippit"))).toBe(visible);
    expect(Boolean(screen.queryByText(/No shipping carriers/))).toBe(!visible);
  });
});

describe("Shiprocket development pilot", () => {
  it.each([
    ["IN", true, true],
    ["IN", false, false],
    ["AU", true, false],
  ] as const)("country %s and catalog entry %s", (country, enabled, visible) => {
    render(
      <ShippingSettingsClient
        supported={{country_code: country, country_name: country, shipping_carriers: ["shiprocket"]} as never}
        configs={enabled ? [{ provider: "mark8ly_mock_shiprocket", mode: "test", enabled: true, simulation: true } as never] : []}
        warehouses={[]}
        editable
        owner
        storeCountry={country}
      />,
    );
    expect(Boolean(screen.queryByText(/Verify a real Shiprocket account/))).toBe(visible);
    expect(Boolean(screen.queryByText(/Shiprocket · India domestic simulation/))).toBe(visible);
    expect(screen.queryByText(/^shiprocket$/i)).toBeNull();
  });
});

describe("step-by-step delivery setup", () => {
  const supported = {
    country_code: "ZZ",
    country_name: "Nowhere",
    shipping_carriers: [],
  } as never;
  const wh = (name: string) => ({ id: name, name }) as never;
  const stepFor = (title: string) =>
    screen.getByText(title).closest("details") as HTMLDetailsElement;

  it("opens the first unfinished step and marks it as needing setup", () => {
    render(
      <ShippingSettingsClient
        supported={supported}
        configs={[]}
        warehouses={[]}
        editable
        storeCountry="ZZ"
        delivery={{ mode: "carrier", free_shipping_min: null, options: [], couriers: [] }}
      />,
    );
    const shipsFrom = stepFor("Ships from");
    expect(shipsFrom.open).toBe(true);
    expect(shipsFrom).toHaveTextContent("Needs setup");
    expect(stepFor("Your delivery partners").open).toBe(false);
    expect(stepFor("Your delivery partners")).toHaveTextContent("Optional");
  });

  it("marks Ships from done and names the warehouse once one exists", () => {
    render(
      <ShippingSettingsClient
        supported={supported}
        configs={[]}
        warehouses={[wh("Sydney depot")]}
        editable
        storeCountry="ZZ"
        delivery={{ mode: "carrier", free_shipping_min: null, options: [], couriers: [] }}
      />,
    );
    const shipsFrom = stepFor("Ships from");
    expect(shipsFrom).toHaveTextContent("Done");
    expect(shipsFrom).toHaveTextContent("Sydney depot");
    expect(shipsFrom.open).toBe(false);
  });

  it("shows the own-delivery step only in own mode and opens it when no option is on", () => {
    const { rerender } = render(
      <ShippingSettingsClient
        supported={supported}
        configs={[]}
        warehouses={[wh("Depot")]}
        editable
        storeCountry="ZZ"
        delivery={{ mode: "carrier", free_shipping_min: null, options: [], couriers: [] }}
      />,
    );
    expect(screen.queryByText("Your delivery options")).not.toBeInTheDocument();
    rerender(
      <ShippingSettingsClient
        supported={supported}
        configs={[]}
        warehouses={[wh("Depot")]}
        editable
        storeCountry="ZZ"
        delivery={{ mode: "own", free_shipping_min: null, options: [], couriers: [] }}
      />,
    );
    const own = stepFor("Your delivery options");
    expect(own.open).toBe(true);
    expect(own).toHaveTextContent("Needs setup");
  });

  it("explains each way of shipping next to its choice", () => {
    render(
      <ShippingSettingsClient
        supported={supported}
        configs={[]}
        warehouses={[]}
        editable
        storeCountry="ZZ"
        delivery={{ mode: "carrier", free_shipping_min: null, options: [], couriers: [] }}
      />,
    );
    expect(screen.getByRole("radio", { name: "Own delivery" })).toHaveAccessibleDescription(
      /choose your couriers/,
    );
    expect(screen.getByRole("radio", { name: "Mark8ly couriers" })).toBeChecked();
  });
});

it.each(["test", "live"] as const)("offers a direct Easyship setup step in %s mode", (mode) => {
  render(<ShippingSettingsClient
    supported={{country_code:"NZ", country_name:"New Zealand", shipping_carriers:["easyship"], easyship_mode:mode} as never}
    configs={[]} warehouses={[]} editable storeCountry="NZ"
  />);
  const step = screen.getByText("Easyship").closest("details");
  expect(step).toHaveTextContent(mode === "test" ? "Test mode" : "Live mode");
  expect(step?.querySelector('input[type="password"]')).toHaveAccessibleName(/Easyship .* token/);
  expect(screen.queryByText(/No shipping carriers/)).toBeNull();
});

it("keeps own rates optional with an active Easyship account", () => {
  render(<ShippingSettingsClient
    supported={{country_code:"NZ", country_name:"New Zealand", shipping_carriers:["easyship"], easyship_mode:"live"} as never}
    configs={[{provider:"easyship",enabled:true,mode:"live"} as never]} warehouses={[]} editable storeCountry="NZ"
    delivery={{ mode:"own", options:[], couriers:[], free_shipping_min:null }}
  />);
  expect(screen.queryByText(/can't check out until/)).toBeNull();
});

it("shows paused Easyship without telling merchants they must enable it", () => {
  render(<ShippingSettingsClient
    supported={{country_code:"NZ", country_name:"New Zealand", shipping_carriers:["easyship"], easyship_mode:"live"} as never}
    configs={[{provider:"easyship",enabled:false,mode:"live"} as never]} warehouses={[]} editable storeCountry="NZ"
  />);
  expect(screen.getByText(/Paused.*resume/i)).toBeInTheDocument();
});
