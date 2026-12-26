import { expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import { PaymentConfigForm } from "./PaymentConfigForm";

vi.mock("@/app/(admin)/settings/payments/actions", () => ({ savePaymentConfig: vi.fn() }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh: vi.fn() }) }));

it.each([true, false])("explains Stripe signing secrets with stored secret %s", (stored) => {
  render(<PaymentConfigForm provider="stripe" initialMode="test" hasWebhookSecret={stored} />);
  expect(screen.getByLabelText("Secret API key")).toHaveAttribute("placeholder", expect.stringContaining("rk_test_"));
  expect(screen.queryByText(/fall back to the API secret|leave blank to use the API secret/i)).toBeNull();
  expect(screen.getByText(stored ? /keep the saved signing secret/i : /register the webhook/i)).toBeVisible();
});

it("locks live store credentials to live mode", () => {
  render(<PaymentConfigForm provider="stripe" fixedMode="live" />);
  expect(screen.getByLabelText("Secret API key")).toHaveAttribute("placeholder", expect.stringContaining("rk_live_"));
  // No second, locked toggle: the Connect panel already shows the mode.
  expect(screen.queryByRole("button", { name: "Test" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Live" })).toBeNull();
});
