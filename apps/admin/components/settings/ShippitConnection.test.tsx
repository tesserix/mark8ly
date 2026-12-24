// @vitest-environment-options {"url":"https://admin.dev.mark8ly.com"}
import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
const { connect, refresh } = vi.hoisted(() => ({
  connect: vi.fn(),
  refresh: vi.fn(),
}));
vi.mock("@/app/(admin)/settings/shipping/shippit-actions", () => ({
  connectShippit: connect,
  enableShippitTracking: vi.fn().mockResolvedValue(false),
}));
vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh }) }));
const toastError = vi.hoisted(() => vi.fn());
vi.mock("@/components/feedback/Toaster", () => ({ useToast: () => ({ toast: { success: vi.fn(), error: toastError } }) }));
import { ShippitConnection } from "./ShippitConnection";
const warehouses = [
  {
    id: "33333333-3333-4333-8333-333333333333",
    name: "Melbourne warehouse",
    country_code: "AU",
    line1: "1 Example Street",
    city: "Melbourne",
    region: "VIC",
    postal_code: "3000",
  },
] as never;
beforeEach(() => vi.clearAllMocks());
describe("Shippit manual connection", () => {
  it("offers provider setup documentation before requesting a write-only key", async () => {
    render(<ShippitConnection warehouses={warehouses} editable available />);
    await userEvent.click(screen.getByRole("button", { name: "Set up" }));
    expect(
      screen.getByRole("link", { name: "Open Shippit staging" }),
    ).toHaveAttribute("href", "https://app.staging.shippit.com/");
    expect(
      screen.getByText(/one account per pickup location/i),
    ).toBeInTheDocument();
    const key = screen.getByLabelText("API key");
    expect(key).toHaveAttribute("type", "password");
    expect(key).toHaveAttribute("autocomplete", "off");
  });
  it("clears the key even after a failed request and shows a safe retry message", async () => {
    connect.mockResolvedValue({
      ok: false,
      message: "Check your Shippit account and try again.",
    });
    render(<ShippitConnection warehouses={warehouses} editable available />);
    await userEvent.click(screen.getByRole("button", { name: "Set up" }));
    const input = screen.getByLabelText("API key");
    await userEvent.type(input, "synthetic-private-key");
    await userEvent.click(
      screen.getByRole("button", { name: "Save and connect" }),
    );
    await waitFor(() =>
      expect(connect).toHaveBeenCalledWith({
        api_key: "synthetic-private-key",
        warehouse_id: "33333333-3333-4333-8333-333333333333",
      }),
    );
    expect(input).toHaveValue("");
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Check your Shippit account",
    );
    expect(screen.queryByText("synthetic-private-key")).not.toBeInTheDocument();
  });
  it("does not advertise full connection when only key and origin were verified", () => {
    render(
      <ShippitConnection
        warehouses={warehouses}
        editable
        available
        existing={
          {
            enabled: false,
            warehouse_name: "Melbourne warehouse",
            country_code: "AU",
            line1: "1 Example Street",
            city: "Melbourne",
            region: "VIC",
            postal_code: "3000",
          } as never
        }
      />,
    );
    expect(
      screen.getByText(/Fulfilment not enabled/),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Save and connect" }),
    ).not.toBeInTheDocument();
  });
});

it("guides owners through staging, matching a pickup location and checking checkout", async () => {
  connect.mockResolvedValue({ ok: true, state: "ready" });
  render(<ShippitConnection warehouses={warehouses} editable available />);
  await userEvent.click(screen.getByRole("button", { name: "Set up" }));
  expect(
    screen.getByRole("link", { name: "Open Shippit staging" }),
  ).toHaveAttribute("href", "https://app.staging.shippit.com/");
  expect(screen.getByText(/Billing Settings/)).toBeInTheDocument();
  expect(screen.getByText(/1 Example Street/)).toBeInTheDocument();
  expect(
    screen.getByText(/Settings → Integrations → API keys/),
  ).toBeInTheDocument();
  await userEvent.type(
    screen.getByLabelText("API key"),
    "synthetic-only",
  );
  await userEvent.click(
    screen.getByRole("button", { name: "Save and connect" }),
  );
  expect(await screen.findByText(/Rates and labels on/)).toBeInTheDocument();
  expect(screen.getByText(/test order/i)).toBeInTheDocument();
  expect(screen.queryByLabelText("API key")).toBeNull();
  expect(refresh).toHaveBeenCalledOnce();
});

it("keeps the key field unavailable without an Australian pickup warehouse", async () => {
  render(<ShippitConnection warehouses={[]} editable available />);
  await userEvent.click(screen.getByRole("button", { name: "Set up" }));
  expect(
    screen.getByRole("link", { name: "Add an Australian warehouse" }),
  ).toHaveAttribute("href", "#warehouses");
  expect(screen.queryByLabelText("API key")).toBeNull();
});

it("allows only an owner to set up tracking for a ready connection", async () => {
  const { rerender } = render(
    <ShippitConnection
      warehouses={warehouses}
      editable={false}
      available
      existing={{ enabled: true } as never}
    />,
  );
  expect(
    screen.queryByRole("button", { name: "Set up tracking updates" }),
  ).toBeNull();
  rerender(
    <ShippitConnection
      warehouses={warehouses}
      editable
      available
      existing={{ enabled: true } as never}
    />,
  );
  await userEvent.click(screen.getByRole("button", { name: "Edit" }));
  await userEvent.click(
    screen.getByRole("button", { name: "Set up tracking updates" }),
  );
  expect(await screen.findByRole("alert")).toHaveTextContent(
    /could not confirm/i,
  );
});

it("shows the API's reason in a visible alert and a toast", async () => {
  connect.mockResolvedValue({ ok: false, message: "Shippit's pickup address doesn't match this warehouse (suburb differ)." });
  render(<ShippitConnection warehouses={warehouses} editable available />);
  await userEvent.click(screen.getByRole("button", { name: "Set up" }));
  await userEvent.type(screen.getByLabelText("API key"), "synthetic-only");
  await userEvent.click(screen.getByRole("button", { name: "Save and connect" }));
  expect(await screen.findByRole("alert")).toHaveTextContent("(suburb differ)");
  expect(toastError).toHaveBeenCalled();
});
