import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

// The "Password updated." screen must always offer a way forward and name
// the admin domain of the environment it is running on, not prod's.

const confirm = vi.fn();
let search = new URLSearchParams();

vi.mock("@/app/reset-password/actions", () => ({
  confirmPasswordResetAction: (...args: unknown[]) => confirm(...args),
}));
vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn() }),
  useSearchParams: () => search,
}));

import { ResetPasswordForm } from "./ResetPasswordForm";

function onHost(hostname: string) {
  Object.defineProperty(window, "location", {
    writable: true,
    value: { hostname, origin: `https://${hostname}` },
  });
}

async function resetPassword() {
  render(<ResetPasswordForm email="founder@example.com" />);
  await userEvent.type(screen.getByLabelText(/^reset code$/i), "123456");
  await userEvent.type(screen.getByLabelText(/^new password$/i), "Not-A-Real-Password-1!");
  await userEvent.type(screen.getByLabelText(/^confirm new password$/i), "Not-A-Real-Password-1!");
  await userEvent.click(screen.getByRole("button", { name: /save new password/i }));
  await screen.findByText("Password updated.");
  expect(confirm).toHaveBeenCalledWith("123456", "Not-A-Real-Password-1!", "founder@example.com");
}

beforeEach(() => {
  confirm.mockReset().mockResolvedValue({ ok: true, passkeysRemoved: 0 });
  search = new URLSearchParams();
});

describe("ResetPasswordForm success screen", () => {
  it("signs in at the returnUrl the user came from", async () => {
    onHost("admin.dev.mark8ly.com");
    search = new URLSearchParams({ returnUrl: "https://bondi-admin.dev.mark8ly.com/dashboard" });
    await resetPassword();
    expect(screen.getByRole("link", { name: "Sign in" }).getAttribute("href")).toBe(
      "/login?returnUrl=https%3A%2F%2Fbondi-admin.dev.mark8ly.com%2Fdashboard",
    );
  });

  it("falls back to the canonical login on the current base domain", async () => {
    onHost("bondi-admin.dev.mark8ly.com");
    await resetPassword();
    expect(screen.getByRole("link", { name: "Sign in" }).getAttribute("href")).toBe(
      "https://admin.dev.mark8ly.com/login?returnUrl=https%3A%2F%2Fbondi-admin.dev.mark8ly.com%2Fdashboard",
    );
  });

  // Canonical host, no returnUrl: there is no store to link to, so ask for it.
  it("builds the sign-in link from the store address the user types", async () => {
    onHost("admin.dev.mark8ly.com");
    await resetPassword();
    expect(screen.queryByRole("link", { name: "Sign in" })).toBeNull();
    await userEvent.type(screen.getByLabelText(/your store's admin address/i), "https://Bondi-admin.dev.mark8ly.com/login");
    expect(screen.getByRole("link", { name: "Sign in" }).getAttribute("href")).toBe(
      "/login?returnUrl=https%3A%2F%2Fbondi-admin.dev.mark8ly.com%2Fdashboard",
    );
  });

  it("names the current environment's admin domain, not prod's", async () => {
    onHost("admin.dev.mark8ly.com");
    await resetPassword();
    expect(screen.getByText(/-admin\.dev\.mark8ly\.com/)).toBeTruthy();
    expect(screen.queryByText(/-admin\.mark8ly\.com/)).toBeNull();
  });
});

describe("ResetPasswordForm passkeys line", () => {
  const line = /the passkeys on your account were removed/i;

  it("shows the passkeys-removed line only when some were removed", async () => {
    onHost("admin.dev.mark8ly.com");
    await resetPassword();
    expect(screen.queryByText(line)).toBeNull();
  });

  it("says so when passkeys were removed", async () => {
    onHost("admin.dev.mark8ly.com");
    confirm.mockResolvedValue({ ok: true, passkeysRemoved: 2 });
    await resetPassword();
    expect(
      screen.getByText("For your safety, the passkeys on your account were removed. You can add a new one after you sign in."),
    ).toBeTruthy();
  });
});
