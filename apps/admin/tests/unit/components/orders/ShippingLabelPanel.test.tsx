/**
 * ShippingLabelPanel read-only mode: staff and viewers may download a
 * label (the API allows orders view) but every other control would 403.
 */

import { describe, it, expect, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import React from "react";

import { ShippingLabelPanel } from "@/components/orders/ShippingLabelPanel";
import type { ShipmentResponse } from "@/lib/api/shipping-api";

const shipment = {
  id: "s1",
  order_id: "o1",
  provider: "shipengine",
  provider_shipment_id: "p1",
  tracking_number: "TRACK1",
  label_url: "",
  service: "ground",
  status: "created",
  currency_code: "AUD",
} as ShipmentResponse;

const getShipment = vi.fn();

vi.mock("@/components/feedback/Toaster", () => ({
  useToast: () => ({ toast: { success: vi.fn(), error: vi.fn(), warning: vi.fn(), info: vi.fn() } }),
}));

vi.mock("@/app/(admin)/orders/[id]/shipping-actions", () => ({
  getShipmentAction: (...a: unknown[]) => getShipment(...a),
  createShipmentAction: vi.fn(),
  updateShipmentStatusAction: vi.fn(),
  emailShipmentLabelAction: vi.fn(),
  refreshShipmentTrackingAction: vi.fn(),
  deleteShipmentAction: vi.fn(),
  schedulePickupAction: vi.fn(),
  cancelShipmentAction: vi.fn(),
}));

const props = { storeId: "st", orderId: "o1", orderStatus: "confirmed" };

describe("ShippingLabelPanel readOnly", () => {
  it("keeps the label download and hides every write control", async () => {
    getShipment.mockResolvedValue(shipment);
    render(<ShippingLabelPanel {...props} readOnly />);
    expect(await screen.findByRole("button", { name: "Download label" })).toBeEnabled();
    for (const name of ["Email label", "Refresh tracking", "Delete shipment", "Reschedule pickup"]) {
      expect(screen.queryByRole("button", { name })).toBeNull();
    }
  });

  it("offers no create form when there is no shipment", async () => {
    getShipment.mockResolvedValue(null);
    const { container } = render(<ShippingLabelPanel {...props} readOnly />);
    await vi.waitFor(() => expect(screen.queryByText(/Loading shipment/)).toBeNull());
    expect(container).toBeEmptyDOMElement();
  });

  it("still shows write controls for editors", async () => {
    getShipment.mockResolvedValue(shipment);
    render(<ShippingLabelPanel {...props} />);
    expect(await screen.findByRole("button", { name: "Email label" })).toBeInTheDocument();
  });
});
