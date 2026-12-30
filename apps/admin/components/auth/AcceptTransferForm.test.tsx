import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

const push = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ push, refresh: vi.fn() }) }));
const acceptTransfer = vi.fn();
vi.mock("@/app/accept-transfer/actions", () => ({ acceptTransfer: (t: string) => acceptTransfer(t) }));

import { AcceptTransferForm } from "./AcceptTransferForm";

describe("AcceptTransferForm", () => {
  beforeEach(() => {
    push.mockReset();
    acceptTransfer.mockReset();
  });

  it("accepts and lands on the Team page", async () => {
    acceptTransfer.mockResolvedValue({ ok: true });
    render(<AcceptTransferForm token="tok-1" />);
    await userEvent.click(screen.getByRole("button", { name: /accept ownership/i }));
    expect(acceptTransfer).toHaveBeenCalledWith("tok-1");
    expect(push).toHaveBeenCalledWith("/settings/team");
  });

  it("shows the refusal and stays", async () => {
    acceptTransfer.mockResolvedValue({ ok: false, code: "owner_changed", message: "The store's owner changed." });
    render(<AcceptTransferForm token="tok-1" />);
    await userEvent.click(screen.getByRole("button", { name: /accept ownership/i }));
    expect(screen.getByRole("alert").textContent).toBe("The store's owner changed.");
    expect(push).not.toHaveBeenCalled();
  });
});
