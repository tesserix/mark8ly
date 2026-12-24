import { describe, it, expect } from "vitest";
import { shippingConnectionName, shippingServiceName } from "./connections";

describe("shipping connection display", () => {
  it("identifies platform and simulation accounts without exposing internal names", () => {
    expect(shippingConnectionName("mark8ly_shipengine")).toBe(
      "Mark8ly shipping",
    );
    expect(shippingConnectionName("mark8ly_mock_delhivery")).toBe(
      "Mark8ly shipping · Simulation",
    );
    expect(shippingConnectionName("shipengine")).toBe("ShipStation");
  });
  it("shows the service name while preserving its opaque account selection", () => {
    const value =
      "ship:v1:" +
      btoa(
        JSON.stringify(["mark8ly_shipengine", "se-selected", "auspost_parcel"]),
      );
    expect(shippingServiceName(value)).toBe("auspost parcel");
    expect(shippingServiceName("express")).toBe("express");
    expect(shippingServiceName("ship:v1:broken")).toBe(
      "Selected shipping service",
    );
  });
});

it("distinguishes Shiprocket from other simulated connections", () => {
  expect(shippingConnectionName("mark8ly_mock_shiprocket")).toBe("Shiprocket · Simulation");
});
