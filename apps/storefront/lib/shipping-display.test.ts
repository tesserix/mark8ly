import { describe, expect, it } from "vitest";
import {
  isFreeRate, prettyCarrier,
  isOwnDelivery,
  rateEstimate,
  rateLabel,
  trackingHref,
} from "./shipping-display";

const carrier = { service: "two_day", estimated_days: 2 };

describe("rateLabel", () => {
  it("uses the seller's name for own rates", () => {
    expect(rateLabel({ service: "own:x", name: "Standard" })).toBe("Standard");
  });
  it("keeps the humanized carrier label", () => {
    expect(rateLabel(carrier)).toBe("2-Day Shipping");
    expect(rateLabel({ service: "fast_lane" })).toBe("Fast lane");
  });
});

describe("rateEstimate", () => {
  it("prefers the seller's estimate", () => {
    expect(rateEstimate({ ...carrier, estimate: "3–6 days" })).toBe("3–6 days");
  });
  it("falls back to estimated_days", () => {
    expect(rateEstimate(carrier)).toBe("Est. 2 business days");
    expect(rateEstimate({ estimated_days: 1 })).toBe("Est. 1 business day");
  });
  it("is null when there is nothing to show", () => {
    expect(rateEstimate({ estimated_days: 0 })).toBeNull();
    expect(rateEstimate({})).toBeNull();
  });
});

describe("trackingHref", () => {
  it("returns https urls only", () => {
    expect(trackingHref({ tracking_url: "https://c.in/t?awb=1" })).toBe(
      "https://c.in/t?awb=1",
    );
    expect(trackingHref({ tracking_url: "http://c.in/t" })).toBeNull();
    expect(trackingHref({ tracking_url: "javascript:alert(1)" })).toBeNull();
    expect(trackingHref({})).toBeNull();
    expect(trackingHref({ tracking_url: "" })).toBeNull();
  });
});

describe("isFreeRate", () => {
  it("is true only for a zero price", () => {
    expect(isFreeRate({ price: "0.00" })).toBe(true);
    expect(isFreeRate({ price: "10.00" })).toBe(false);
    expect(isFreeRate({ price: "0.01" })).toBe(false);
  });
});

describe("isOwnDelivery", () => {
  it("spots the own entry /shipping-options returns in own mode", () => {
    expect(isOwnDelivery([{ carrier: "own" }])).toBe(true);
    expect(isOwnDelivery([{ carrier: "shipengine" }])).toBe(false);
    expect(isOwnDelivery([])).toBe(false);
  });
});

it("does not describe a mixed checkout as own delivery only", () => {
  expect(
    isOwnDelivery([{ carrier: "own" }, { carrier: "mark8ly_delhivery" }]),
  ).toBe(false);
});

it("labels simulated carrier rates explicitly", () => {
  expect(
    rateLabel({
      service: "opaque-selection",
      service_name: "auspost_parcel_post",
      simulation: true,
    }),
  ).toBe("Simulation · Auspost parcel post");
});

it("identifies the quote source without mislabelling manual or simulated services", () => {
  const rate = { service: "opaque", service_name: "auspost parcel post", provider: "shipengine" };
  expect(rateLabel(rate)).toBe("Auspost parcel post");
  expect(rateLabel({ ...rate, service_name: "CouriersPlease · Parcel" })).toBe("CouriersPlease · Parcel");
  expect(rateLabel({ ...rate, provider: "mark8ly_mock_shipengine", simulation: true }))
    .toBe("Simulation · ShipStation · Auspost parcel post");
  expect(rateLabel({ ...rate, provider: "own", name: "Local delivery" })).toBe("Local delivery");
});

it("shows the allocated courier and service without the integration", () => {
  expect(rateLabel({provider:"shippit",carrier:"AramexAuNz",service:"encoded",name:"Express"})).toBe("Aramex · Express");
});

it("identifies Shiprocket test quotes unambiguously", () => {
  expect(rateLabel({ provider: "mark8ly_mock_shiprocket", simulation: true, service: "standard" })).toBe("Simulation · Shiprocket · Standard Shipping");
});

it("shows the courier service for sandbox and live quotes", () => {
  const rate = { service: "opaque", provider: "easyship", service_name: "DHL - Priority" };
  expect(rateLabel(rate)).toBe("DHL - Priority");
  expect(rateLabel({ ...rate, simulation: true })).toBe("DHL - Priority");
});

it("shows the duties warning only on international Easyship rates", async () => {
  const { deliveryNote } = await import("./shipping-display");
  expect(deliveryNote({provider:"easyship",international:true})).toMatch(/Import duties/);
  expect(deliveryNote({provider:"easyship"})).toBeNull();
  expect(deliveryNote({provider:"own",international:true})).toBeNull();
});

it("names manual delivery in mixed checkout and distinguishes free from invalid prices", () => {
  expect(prettyCarrier("own")).toBe("Store delivery");
  expect(isFreeRate({price:"0.00"})).toBe(true);
  expect(isFreeRate({price:"0.01"})).toBe(false);
  expect(isFreeRate({price:"0oops"})).toBe(false);
});

it("shows a speed-grouped option by speed, with days and courier underneath", () => {
  const std = { provider: "shippit", carrier: "AramexAuNz", service: "x", service_name: "standard", tier: "standard" as const, name: "Standard", estimated_days: 3 };
  expect(rateLabel(std)).toBe("Standard");
  expect(rateEstimate(std)).toBe("3 business days · Aramex");
  const exp = { provider: "shipengine", carrier: "aramex_au", service: "y", service_name: "Aramex AU · Priority", tier: "express" as const, name: "Express", estimated_days: 0 };
  expect(rateLabel(exp)).toBe("Express");
  expect(rateEstimate(exp)).toBe("Aramex AU");
  expect(rateEstimate({ ...exp, estimated_days: 1 })).toBe("Next business day · Aramex AU");
  expect(rateEstimate({ estimated_days: 2 })).toBe("Est. 2 business days");
});
