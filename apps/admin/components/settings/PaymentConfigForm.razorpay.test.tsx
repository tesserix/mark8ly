import { describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

const save = vi.hoisted(() => vi.fn());
vi.mock("@/app/(admin)/settings/payments/actions", () => ({ savePaymentConfig: save }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh: vi.fn() }) }));

import { PaymentConfigForm } from "./PaymentConfigForm";

describe("PaymentConfigForm — Razorpay", () => {
  it("labels the two boxes the way Razorpay does", () => {
    render(<PaymentConfigForm provider="razorpay" initialMode="live" />);
    expect(screen.getByLabelText("Key ID")).toBeInTheDocument();
    expect(screen.getByLabelText("Key Secret")).toBeInTheDocument();
  });

  it("flags a test key in Live mode before saving", async () => {
    const user = userEvent.setup();
    render(<PaymentConfigForm provider="razorpay" initialMode="live" />);
    await user.type(screen.getByLabelText("Key ID"), "rzp_test_aaaaaaaaaaaaaa");
    const problem = screen.getByText("This is a test key. Switch to Test mode, or paste your Live keys.");
    // Announced to screen readers, and tied to the field it is about.
    expect(problem).toHaveAttribute("aria-live", "polite");
    expect(screen.getByLabelText("Key ID")).toHaveAttribute("aria-describedby", problem.id);
    expect(screen.getByRole("button", { name: "Save configuration" })).toBeDisabled();
    expect(save).not.toHaveBeenCalled();
  });

  it("shows Razorpay's answer when it rejects the keys", async () => {
    save.mockResolvedValueOnce({
      ok: false,
      code: "keys_rejected",
      message: "Razorpay rejected these keys. Generate new keys in Razorpay and save them here.",
    });
    const user = userEvent.setup();
    render(<PaymentConfigForm provider="razorpay" initialMode="live" />);
    await user.type(screen.getByLabelText("Key ID"), "rzp_live_aaaaaaaaaaaaaa");
    await user.type(screen.getByLabelText("Key Secret"), "ssssssssssssssssssssssss");
    await user.click(screen.getByRole("button", { name: "Save configuration" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Razorpay rejected these keys. Generate new keys in Razorpay and save them here.",
    );
  });
});
