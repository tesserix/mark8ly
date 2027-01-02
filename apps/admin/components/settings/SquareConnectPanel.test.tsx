import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

const actions = vi.hoisted(() => ({ startSquareConnectAction: vi.fn() }));
const params = vi.hoisted(() => ({ value: new URLSearchParams() }));
vi.mock("@/app/(admin)/settings/payments/actions", () => actions);
vi.mock("next/navigation", () => ({ useSearchParams: () => params.value }));

import { SquareConnectPanel } from "./SquareConnectPanel";

const connected = {
  id: "1", provider: "square", api_key: "", secret_key: "", webhook_secret: "", mode: "test" as const,
  is_active: true, created_at: "", updated_at: "", connection: "connect" as const, square_merchant_id: "MLR1",
};

beforeEach(() => {
  actions.startSquareConnectAction.mockReset();
  params.value = new URLSearchParams();
});

describe("SquareConnectPanel", () => {
  it("sends the seller to Square's own approval page", async () => {
    actions.startSquareConnectAction.mockResolvedValue({
      ok: true, url: "https://connect.squareupsandbox.com/oauth2/authorize?client_id=x",
    });
    const assign = vi.fn();
    vi.stubGlobal("location", { ...window.location, assign });
    render(<SquareConnectPanel />);
    await userEvent.click(screen.getByRole("button", { name: "Continue to Square" }));
    expect(assign).toHaveBeenCalledWith("https://connect.squareupsandbox.com/oauth2/authorize?client_id=x");
    vi.unstubAllGlobals();
  });

  it("refuses to follow a link that is not Square's", async () => {
    actions.startSquareConnectAction.mockResolvedValue({ ok: true, url: "https://evil.example/oauth2/authorize" });
    const assign = vi.fn();
    vi.stubGlobal("location", { ...window.location, assign });
    render(<SquareConnectPanel />);
    await userEvent.click(screen.getByRole("button", { name: "Continue to Square" }));
    expect(assign).not.toHaveBeenCalled();
    expect(screen.getByRole("alert")).toHaveTextContent("Square didn't connect");
    vi.unstubAllGlobals();
  });

  it("shows the connected account", () => {
    render(<SquareConnectPanel config={connected} />);
    expect(screen.getByText("Connected with Square")).toBeInTheDocument();
    expect(screen.getByText("MLR1")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Continue to Square" })).not.toBeInTheDocument();
  });

  it("asks to reconnect when access was removed in Square", () => {
    render(<SquareConnectPanel config={{ ...connected, is_active: false }} />);
    expect(screen.getByText(/access was removed in Square/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Reconnect Square" })).toBeInTheDocument();
  });

  it("explains why a connection was refused", () => {
    params.value = new URLSearchParams("square=failed&reason=location_unusable");
    render(<SquareConnectPanel />);
    expect(screen.getByRole("alert")).toHaveTextContent("main Square location");
  });
});
