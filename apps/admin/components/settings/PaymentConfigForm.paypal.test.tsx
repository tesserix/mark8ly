import { describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

const save = vi.hoisted(() => vi.fn());
vi.mock("@/app/(admin)/settings/payments/actions", () => ({ savePaymentConfig: save }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh: vi.fn() }) }));

import { PaymentConfigForm } from "./PaymentConfigForm";

const url = "https://api.mark8ly.com/api/v1/webhooks/aus-store/paypal";

describe("PaymentConfigForm — PayPal", () => {
  it("uses PayPal's names for the keys and asks for no webhook secret", () => {
    render(<PaymentConfigForm provider="paypal" initialMode="test" webhookUrl={url} />);
    expect(screen.getByLabelText("Client ID")).toBeInTheDocument();
    expect(screen.getByLabelText("Client secret")).toBeInTheDocument();
    expect(screen.queryByLabelText("Webhook signing secret")).not.toBeInTheDocument();
    expect(screen.getByText(url)).toBeInTheDocument();
  });

  it("shows PayPal's answer when it rejects the keys", async () => {
    save.mockResolvedValueOnce({ ok: false, code: "keys_rejected", message: "PayPal rejected this client ID and secret." });
    const user = userEvent.setup();
    render(<PaymentConfigForm provider="paypal" initialMode="test" webhookUrl={url} />);
    await user.type(screen.getByLabelText("Client ID"), "client-id");
    await user.type(screen.getByLabelText("Client secret"), "client-secret");
    await user.click(screen.getByRole("button", { name: "Save and connect" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("PayPal rejected this client ID and secret.");
    expect(save.mock.calls[0][0]).not.toHaveProperty("webhook_secret");
  });
});
