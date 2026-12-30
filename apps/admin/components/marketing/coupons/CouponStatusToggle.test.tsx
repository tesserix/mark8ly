import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";

const refresh = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh }) }));

import { CouponStatusToggle } from "./CouponStatusToggle";

describe("CouponStatusToggle", () => {
  beforeEach(() => {
    refresh.mockReset();
    vi.restoreAllMocks();
  });

  it("turns on a paused code", async () => {
    const fetchMock = vi.spyOn(global, "fetch").mockResolvedValue(new Response("{}", { status: 200 }));
    render(<CouponStatusToggle id="cp-1" status="disabled" />);
    fireEvent.click(screen.getByRole("button", { name: "Turn on" }));
    await waitFor(() => expect(refresh).toHaveBeenCalled());
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/marketing/coupons/cp-1/status",
      expect.objectContaining({ method: "POST", body: JSON.stringify({ enabled: true }) }),
    );
  });

  it("turns off an active code and shows a refusal", async () => {
    vi.spyOn(global, "fetch").mockResolvedValue(
      new Response(JSON.stringify({ message: "Not allowed" }), { status: 403 }),
    );
    render(<CouponStatusToggle id="cp-1" status="active" />);
    fireEvent.click(screen.getByRole("button", { name: "Turn off" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Not allowed");
    expect(refresh).not.toHaveBeenCalled();
  });

  it("offers nothing for an expired code", () => {
    const { container } = render(<CouponStatusToggle id="cp-1" status="expired" />);
    expect(container).toBeEmptyDOMElement();
  });
});
