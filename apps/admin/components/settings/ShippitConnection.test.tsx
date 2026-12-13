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
}));
vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh }) }));
import { ShippitConnection } from "./ShippitConnection";
const warehouses = [
  { id: "33333333-3333-4333-8333-333333333333", name: "Melbourne warehouse" },
] as never;
beforeEach(() => vi.clearAllMocks());
describe("Shippit manual connection", () => {
  it("offers provider setup documentation before requesting a write-only key", async () => {
    render(<ShippitConnection warehouses={warehouses} editable available />);
    await userEvent.click(screen.getByText("Set up Shippit"));
    expect(
      screen.getByRole("link", { name: "Create a Shippit account" }),
    ).toHaveAttribute("href", "https://www.shippit.com/");
    expect(
      screen.getByRole("link", { name: "Shippit API key guide" }),
    ).toHaveAttribute(
      "href",
      "https://developer.shippit.com/dev_guide/using_apis/authentication.html",
    );
    const key = screen.getByLabelText("Shippit staging API key");
    expect(key).toHaveAttribute("type", "password");
    expect(key).toHaveAttribute("autocomplete", "off");
    expect(
      screen.getByText(/one Shippit account and key per pickup location/i),
    ).toBeInTheDocument();
  });
  it("clears the key even after a failed request and shows a safe retry message", async () => {
    connect.mockResolvedValue({
      ok: false,
      message: "Check your Shippit account and try again.",
    });
    render(<ShippitConnection warehouses={warehouses} editable available />);
    await userEvent.click(screen.getByText("Set up Shippit"));
    const input = screen.getByLabelText("Shippit staging API key");
    await userEvent.type(input, "synthetic-private-key");
    await userEvent.click(
      screen.getByRole("button", { name: "Verify and connect" }),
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
          { enabled: false, warehouse_name: "Melbourne warehouse" } as never
        }
      />,
    );
    expect(
      screen.getByText("Verified · fulfilment not enabled"),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Verify and connect" }),
    ).not.toBeInTheDocument();
  });
});
