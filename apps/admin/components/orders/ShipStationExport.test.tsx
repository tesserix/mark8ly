import { expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { exportStationOrder } from "@/app/(admin)/orders/[id]/actions";
import { ShipStationExport } from "./ShipStationExport";

vi.mock("@/app/(admin)/orders/[id]/actions", () => ({ exportStationOrder: vi.fn() }));

it("exports only on request and shows the remote order and status", async () => {
  vi.mocked(exportStationOrder).mockResolvedValueOnce(null).mockResolvedValueOnce({
    shipment_id: "se-123", shipment_number: "M-001", shipment_status: "pending",
  });
  render(<ShipStationExport storeId="store" orderId="order" />);
  expect(exportStationOrder).not.toHaveBeenCalled();
  const button = screen.getByRole("button", { name: "Send paid order to ShipStation" });
  await userEvent.click(button);
  expect(await screen.findByRole("alert")).toBeVisible();
  await userEvent.click(button);
  expect(exportStationOrder).toHaveBeenCalledWith("store", "order");
  expect(await screen.findByRole("status")).toHaveTextContent("M-001 · se-123 · pending");
});

it("distinguishes a plan restriction from an unconfirmed export", async () => {
  vi.mocked(exportStationOrder).mockResolvedValueOnce({ restricted: true });
  render(<ShipStationExport storeId="store" orderId="order" />);
  await userEvent.click(screen.getByRole("button"));
  expect(await screen.findByRole("alert")).toHaveTextContent("ShipStation plan");
});

it("sends an Easyship draft only on merchant request", async () => {
  vi.mocked(exportStationOrder).mockResolvedValueOnce({
    shipment_id: "ES123", shipment_number: "M8-order", shipment_status: "Review in Easyship",
  });
  render(<ShipStationExport easyship storeId="store" orderId="order" />);
  await userEvent.click(screen.getByRole("button", { name: "Send paid order to Easyship" }));
  expect(exportStationOrder).toHaveBeenCalledWith("store", "order", true);
  expect(await screen.findByRole("status")).toHaveTextContent("ES123");
});

it("shows a stable Easyship lookup reference after reload without sending", () => {
  vi.mocked(exportStationOrder).mockClear();
  render(<ShipStationExport easyship storeId="store" orderId="abc" />);
  expect(screen.getByText("M8-abc")).toBeVisible();
  expect(exportStationOrder).not.toHaveBeenCalled();
});

it("checks Easyship without requesting export and hides send for a matching draft", async () => {
  vi.mocked(exportStationOrder).mockClear().mockResolvedValueOnce({
    shipment_id: "ES123", shipment_number: "M8-abc", shipment_status: "Label: generated",
  });
  render(<ShipStationExport easyship storeId="store" orderId="abc" />);
  await userEvent.click(screen.getByRole("button", { name: "Check Easyship status" }));
  expect(exportStationOrder).toHaveBeenCalledWith("store", "abc", true, "lookup");
  expect(await screen.findByRole("status")).toHaveTextContent("Label: generated");
  expect(screen.queryByRole("button", { name: /Send paid/ })).toBeNull();
});

it("refreshes the connected Easyship order automatically without sending it", async () => {
  vi.mocked(exportStationOrder).mockClear().mockResolvedValueOnce({
    shipment_id: "ES123", shipment_number: "M8-abc", shipment_status: "In transit",
  });
  render(<ShipStationExport easyship storeId="store" orderId="abc" />);
  expect(await screen.findByRole("status", {}, {timeout: 2500})).toHaveTextContent("In transit");
  expect(exportStationOrder).toHaveBeenCalledExactlyOnceWith("store", "abc", true, "lookup");
});
