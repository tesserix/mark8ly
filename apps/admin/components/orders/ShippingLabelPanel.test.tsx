import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { ShippingLabelPanel } from "./ShippingLabelPanel";

const getShipment = vi.hoisted(() => vi.fn());
vi.mock("@/app/(admin)/orders/[id]/shipping-actions", () => ({
  getShipmentAction: getShipment,
}));
vi.mock("@/components/feedback/Toaster", () => ({ useToast: () => ({ toast: vi.fn() }) }));
afterEach(() => { cleanup(); vi.useRealTimers(); });

it("refreshes stored Shippit status without losing the label on a failed read", async () => {
  vi.useFakeTimers();
  const shipment = {id:"one",provider:"shippit",tracking_number:"PPdemo",tracking_url:"https://app.staging.shippit.com/tracking/ppdemo",status:"pending"};
  getShipment.mockResolvedValueOnce(shipment).mockResolvedValueOnce(null)
    .mockResolvedValue({...shipment,status:"delivered"});
  render(<ShippingLabelPanel storeId="store" orderId="order" orderStatus="confirmed" readOnly />);
  await act(() => vi.advanceTimersByTimeAsync(0));
  await act(() => vi.advanceTimersByTimeAsync(5000));
  expect(screen.getByRole("link",{name:"PPdemo"}).getAttribute("href")).toBe(shipment.tracking_url);
  expect(screen.getByText("pending")).toBeTruthy();
  await act(() => vi.advanceTimersByTimeAsync(5000));
  expect(screen.getByText("delivered")).toBeTruthy();
  await act(() => vi.advanceTimersByTimeAsync(10000));
  expect(getShipment).toHaveBeenCalledTimes(3);
});
