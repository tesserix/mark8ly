import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

const actions = vi.hoisted(() => ({ testPayment: vi.fn(), startStripeConnectAction: vi.fn(), disconnectStripeAction: vi.fn() }));
const params = vi.hoisted(() => ({ value: new URLSearchParams() }));
vi.mock("@/app/(admin)/settings/payments/actions", () => actions);
vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh: vi.fn() }), useSearchParams: () => params.value }));

import { StripeConnectPanel } from "./StripeConnectPanel";

const connected = {
  id: "1", provider: "stripe", api_key: "", secret_key: "", webhook_secret: "", mode: "live" as const,
  is_active: true, created_at: "", updated_at: "", connection: "connect" as const, stripe_account_id: "acct_1AbCd",
};

beforeEach(() => {
  actions.startStripeConnectAction.mockReset();
  actions.disconnectStripeAction.mockReset();
  params.value = new URLSearchParams();
});

describe("StripeConnectPanel", () => {
  it("offers one-click connection when Stripe is not connected", async () => {
    actions.startStripeConnectAction.mockResolvedValue({ ok: true, url: "https://connect.stripe.com/oauth/authorize?x=1" });
    const assign = vi.fn();
    vi.stubGlobal("location", { ...window.location, assign });
    const user = userEvent.setup();
    render(<StripeConnectPanel />);
    await user.click(screen.getByRole("button", { name: "Continue" }));
    expect(actions.startStripeConnectAction).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Connect with Stripe" }));
    expect(assign).toHaveBeenCalledWith("https://connect.stripe.com/oauth/authorize?x=1");
    vi.unstubAllGlobals();
  });

  it("requires confirmation before replacing keys", async () => {
    render(<StripeConnectPanel config={{ ...connected, connection: "keys", stripe_account_id: undefined }} />);
    await userEvent.click(screen.getByRole("button", { name: "Continue" }));
    const start = screen.getByRole("button", { name: "Connect with Stripe" });
    expect(start).toBeDisabled();
    await userEvent.click(screen.getByRole("checkbox"));
    expect(start).toBeEnabled();
  });

  it("shows the connected account and disconnects", async () => {
    actions.disconnectStripeAction.mockResolvedValue({ ok: true });
    const user = userEvent.setup();
    render(<StripeConnectPanel config={connected} />);
    expect(screen.getByText(/Connected with Stripe/)).toBeInTheDocument();
    expect(screen.getByText("acct_1AbCd")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Disconnect Stripe" }));
    expect(actions.disconnectStripeAction).toHaveBeenCalled();
  });

  it("says when Stripe didn't connect", () => {
    params.value = new URLSearchParams("stripe=failed");
    render(<StripeConnectPanel />);
    expect(screen.getByRole("alert")).toHaveTextContent("Stripe didn't connect. Try again, or contact us if it keeps failing.");
  });

  it("shows a start error from the server", async () => {
    actions.startStripeConnectAction.mockResolvedValue({ ok: false, code: "connect_unavailable", message: "Not yet." });
    const user = userEvent.setup();
    render(<StripeConnectPanel />);
    await user.click(screen.getByRole("button", { name: "Continue" }));
    expect(actions.startStripeConnectAction).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Connect with Stripe" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Not yet.");
  });
});

describe("StripeConnectPanel — revoked", () => {
  it("asks to reconnect when access was removed in Stripe", () => {
    render(<StripeConnectPanel config={{ ...connected, is_active: false }} />);
    expect(screen.getByText(/access was removed in Stripe/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Reconnect Stripe" })).toBeInTheDocument();
    expect(screen.queryByText(/Connected with Stripe/)).toBeNull();
  });
});

it("checks access after return and lets the seller retry", async () => {
  params.value = new URLSearchParams("stripe=connected");
  actions.testPayment.mockResolvedValueOnce({ ok: true, success: false, error: "Access denied" })
    .mockResolvedValueOnce({ ok: true, success: true });
  render(<StripeConnectPanel config={connected} />);
  const check = screen.getByRole("button", { name: "Verify connection" });
  await userEvent.click(check);
  expect(await screen.findByRole("alert")).toHaveTextContent("Access denied");
  await userEvent.click(check);
  expect(actions.testPayment).toHaveBeenCalledWith("stripe");
  expect(await screen.findByText(/Account access verified/)).toBeVisible();
});

it("does not trust the return parameter alone", () => {
  params.value = new URLSearchParams("stripe=connected");
  render(<StripeConnectPanel />);
  expect(screen.queryByText(/Stripe is connected/)).toBeNull();
  expect(screen.queryByRole("button", { name: "Verify connection" })).toBeNull();
});

import { PaymentSettingsClient } from "./PaymentSettingsClient";

const supported = {
  country_code: "AU", country_name: "Australia", currency_code: "AUD",
  payment_providers: ["stripe"], shipping_carriers: [], tax_strategy: "flat_rate",
};

it("keeps manual setup collapsed until requested", async () => {
  render(<PaymentSettingsClient supported={supported} configs={[]} editable stripeConnectEnabled taxConfig={null} />);
  await userEvent.click(screen.getByRole("button", { name: "Set up Stripe" }));
  expect(screen.getByText(/Step 1 of 3/)).toBeVisible();
  const summary = screen.getByText(/Configure API keys/);
  expect(summary.closest("details")).not.toHaveAttribute("open");
  await userEvent.click(summary);
  expect(summary.closest("details")).toHaveAttribute("open");
});

it("opens the Stripe card on return", () => {
  params.value = new URLSearchParams("stripe=connected");
  render(<PaymentSettingsClient supported={supported} configs={[connected]} editable stripeConnectEnabled taxConfig={null} />);
  expect(screen.getByText(/Step 3 of 3/)).toBeVisible();
  expect(screen.queryByText(/Configure API keys/)).toBeNull();
});
