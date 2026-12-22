/**
 * ShippingLabelPanel read-only mode: staff and viewers may download a
 * label (the API allows orders view) but every other control would 403.
 */

import { describe, it, expect, vi } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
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
const listConnections = vi.fn();
const createShipment = vi.fn();

vi.mock("@/components/feedback/Toaster", () => ({
  useToast: () => ({
    toast: {
      success: vi.fn(),
      error: vi.fn(),
      warning: vi.fn(),
      info: vi.fn(),
    },
  }),
}));

vi.mock("@/app/(admin)/orders/[id]/shipping-actions", () => ({
  getShipmentAction: (...a: unknown[]) => getShipment(...a),
  createShipmentAction: (...args: unknown[]) => createShipment(...args),
  getShippingConnectionsAction: (...args: unknown[]) =>
    listConnections(...args),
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
    expect(
      await screen.findByRole("button", { name: "Download label" }),
    ).toBeEnabled();
    for (const name of [
      "Email label",
      "Refresh tracking",
      "Delete shipment",
      "Reschedule pickup",
      "Schedule pickup",
    ]) {
      expect(screen.queryByRole("button", { name })).toBeNull();
    }
  });

  it("offers no create form when there is no shipment", async () => {
    getShipment.mockResolvedValue(null);
    const { container } = render(<ShippingLabelPanel {...props} readOnly />);
    await vi.waitFor(() =>
      expect(screen.queryByText(/Loading shipment/)).toBeNull(),
    );
    expect(container).toBeEmptyDOMElement();
  });

  it("still shows write controls for editors", async () => {
    getShipment.mockResolvedValue(shipment);
    render(<ShippingLabelPanel {...props} />);
    expect(
      await screen.findByRole("button", { name: "Email label" }),
    ).toBeInTheDocument();
  });
});

describe("ShippingLabelPanel selected connection", () => {
  it("preserves the opaque customer selection when generating a simulated label", async () => {
    getShipment.mockResolvedValue(null);
    listConnections.mockResolvedValue({
      ok: true,
      data: [
        {
          provider: "mark8ly_mock_shipengine",
          name: "Mark8ly shipping",
          simulation: true,
        },
      ],
    });
    createShipment.mockResolvedValue({
      ok: true,
      data: { ...shipment, provider: "mark8ly_mock_shipengine" },
    });
    const selection =
      "ship:v1:" +
      btoa(
        JSON.stringify([
          "mark8ly_mock_shipengine",
          "se-sim-au",
          "auspost_parcel_post",
        ]),
      );
    render(
      <ShippingLabelPanel
        {...props}
        customerCarrier="mark8ly_mock_shipengine"
        customerService={selection}
      />,
    );
    fireEvent.click(
      await screen.findByRole("button", { name: "Create shipping label" }),
    );
    await waitFor(() =>
      expect(
        screen.getByRole("button", { name: "Approve & generate label" }),
      ).toBeEnabled(),
    );
    expect(screen.getByText(/Simulation only/)).toBeInTheDocument();
    fireEvent.click(
      screen.getByRole("button", { name: "Approve & generate label" }),
    );
    await waitFor(() =>
      expect(createShipment).toHaveBeenCalledWith("st", "o1", {
        provider: "mark8ly_mock_shipengine",
        service: selection,
      }),
    );
  });
  it("does not silently replace an unavailable customer connection", async () => {
    getShipment.mockResolvedValue(null);
    listConnections.mockResolvedValue({
      ok: true,
      data: [{ provider: "shipengine", name: "ShipEngine" }],
    });
    render(
      <ShippingLabelPanel
        {...props}
        customerCarrier="mark8ly_mock_shipengine"
        customerService="ship:v1:unavailable"
      />,
    );
    fireEvent.click(
      await screen.findByRole("button", { name: "Create shipping label" }),
    );
    await screen.findByRole("alert");
    expect(
      screen.getByRole("button", { name: "Approve & generate label" }),
    ).toBeDisabled();
  });
});

describe("ShippingLabelPanel pickup link", () => {
  it("offers Schedule pickup when none is booked, Reschedule once it is", async () => {
    getShipment.mockResolvedValue(shipment);
    const { unmount } = render(<ShippingLabelPanel {...props} />);
    expect(await screen.findByRole("button", { name: "Schedule pickup" })).toBeInTheDocument();
    unmount();
    getShipment.mockResolvedValue({ ...shipment, pickup_scheduled_for: "2026-12-23T08:30:00Z" });
    render(<ShippingLabelPanel {...props} />);
    expect(await screen.findByRole("button", { name: "Reschedule pickup" })).toBeInTheDocument();
  });
});

describe("ShippingLabelPanel cancelled shipment", () => {
  it("drops label, tracking and pickup actions once the carrier cancelled it", async () => {
    getShipment.mockResolvedValue({
      ...shipment,
      status: "pending",
      pickup_scheduled_for: "2026-12-23T08:30:00Z",
      cancel_action: "cancel_forward",
      cancel_status: "succeeded",
    });
    render(<ShippingLabelPanel {...props} />);
    expect(await screen.findByRole("button", { name: "Remove shipment" })).toBeInTheDocument();
    expect(screen.getByText("cancelled")).toBeInTheDocument();
    for (const name of ["Download label", "Email label", "Refresh tracking", "Reschedule pickup", "Mark delivered"]) {
      expect(screen.queryByRole("button", { name })).toBeNull();
    }
    expect(screen.queryByText(/Pickup/)).toBeNull();
  });
});
