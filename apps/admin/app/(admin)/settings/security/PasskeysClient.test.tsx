import { afterEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

const actions = vi.hoisted(() => ({
  beginPasskeyRegistration: vi.fn(),
  finishPasskeyRegistration: vi.fn(),
  renamePasskeyAction: vi.fn(),
  removePasskeyAction: vi.fn(),
}));
vi.mock("./passkey-actions", () => actions);
const webauthn = vi.hoisted(() => ({ startRegistration: vi.fn() }));
vi.mock("@simplewebauthn/browser", () => webauthn);

import { PasskeysClient } from "./PasskeysClient";

const mk = (i: number, lastUsedAt: string | null = null) => ({
  id: `p${i}`,
  name: `Key ${i}`,
  createdAt: "2026-03-05T10:00:00Z",
  lastUsedAt,
});

afterEach(() => vi.clearAllMocks());

describe("PasskeysClient", () => {
  it("lists passkeys with dates", () => {
    render(<PasskeysClient initialPasskeys={[mk(1, "2026-04-09T10:00:00Z"), mk(2)]} customAdminHost={false} host="bondi-admin.mark8ly.com" />);
    expect(screen.getByText("Key 1")).toBeInTheDocument();
    expect(screen.getAllByText(new RegExp(`Added ${new Date("2026-03-05T10:00:00Z").toLocaleDateString()}`))).toHaveLength(2);
    expect(screen.getByText(new RegExp(`Last used ${new Date("2026-04-09T10:00:00Z").toLocaleDateString()}`))).toBeInTheDocument();
    expect(screen.getByText(/Not used yet/)).toBeInTheDocument();
  });

  it("remove asks first and removes", async () => {
    actions.removePasskeyAction.mockResolvedValue({ ok: true, data: null });
    render(<PasskeysClient initialPasskeys={[mk(1)]} customAdminHost={false} host="bondi-admin.mark8ly.com" />);
    await userEvent.click(screen.getByRole("button", { name: "Remove" }));
    expect(screen.getByText(/Any device signed in with it will be signed out/)).toBeInTheDocument();
    expect(actions.removePasskeyAction).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole("button", { name: "Remove passkey" }));
    await waitFor(() => expect(actions.removePasskeyAction).toHaveBeenCalledWith("p1"));
    await waitFor(() => expect(screen.queryByText("Key 1")).not.toBeInTheDocument());
  });

  it("add is disabled at ten", () => {
    render(<PasskeysClient initialPasskeys={Array.from({ length: 10 }, (_, i) => mk(i))} customAdminHost={false} host="bondi-admin.mark8ly.com" />);
    expect(screen.getByRole("button", { name: "Add a passkey" })).toBeDisabled();
    expect(screen.getByText("You can have up to 10 passkeys.")).toBeInTheDocument();
  });

  it("re-sign-in message on reauthentication_required", async () => {
    actions.beginPasskeyRegistration.mockResolvedValue({ ok: false, code: "reauthentication_required", message: "x" });
    render(<PasskeysClient initialPasskeys={[]} customAdminHost={false} host="bondi-admin.mark8ly.com" />);
    await userEvent.click(screen.getByRole("button", { name: "Add a passkey" }));
    expect(await screen.findByText("For your security, sign in again to add a passkey.")).toBeInTheDocument();
    const href = screen.getByRole("link", { name: "Sign in again" }).getAttribute("href")!;
    expect(href).toBe(
      `https://admin.mark8ly.com/login?returnUrl=${encodeURIComponent("https://bondi-admin.mark8ly.com/settings/security")}`,
    );
  });

  it("shows a load error instead of the list", () => {
    render(<PasskeysClient initialPasskeys={[]} customAdminHost={false} loadError host="bondi-admin.mark8ly.com" />);
    expect(screen.getByText("Couldn't load your passkeys. Try again later.")).toBeInTheDocument();
  });

  it("custom admin domain note", () => {
    render(<PasskeysClient initialPasskeys={[]} customAdminHost />);
    expect(screen.getByText(/Passkeys aren't available on this address/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Add a passkey" })).not.toBeInTheDocument();
  });
});
