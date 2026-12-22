import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";

const refresh = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh }) }));

import { GiftCardStatusToggle } from "./GiftCardStatusToggle";

describe("GiftCardStatusToggle", () => {
  beforeEach(() => {
    refresh.mockReset();
    vi.restoreAllMocks();
  });

  it("disables an active card", async () => {
    const fetchMock = vi.spyOn(global, "fetch").mockResolvedValue(new Response("{}", { status: 200 }));
    render(<GiftCardStatusToggle id="gc-1" status="active" />);
    fireEvent.click(screen.getByRole("button", { name: "Disable card" }));
    await waitFor(() => expect(refresh).toHaveBeenCalled());
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/marketing/gift-cards/gc-1/status",
      expect.objectContaining({ method: "POST", body: JSON.stringify({ enabled: false }) }),
    );
  });

  it("re-enables a disabled card and shows a refusal", async () => {
    vi.spyOn(global, "fetch").mockResolvedValue(
      new Response(JSON.stringify({ message: "Not allowed" }), { status: 403 }),
    );
    render(<GiftCardStatusToggle id="gc-1" status="disabled" />);
    fireEvent.click(screen.getByRole("button", { name: "Enable card" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Not allowed");
    expect(refresh).not.toHaveBeenCalled();
  });

  it("offers nothing for a depleted or refunded card", () => {
    const { container } = render(<GiftCardStatusToggle id="gc-1" status="depleted" />);
    expect(container).toBeEmptyDOMElement();
  });
});
