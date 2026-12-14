import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

const actions = vi.hoisted(() => ({
  listPasskeysAction: vi.fn(),
  beginPasskeyRegistration: vi.fn(),
  finishPasskeyRegistration: vi.fn(),
  clearPasskeyOffer: vi.fn(),
}));
vi.mock("@/app/(admin)/settings/security/passkey-actions", () => actions);

const webauthn = vi.hoisted(() => ({ browserSupportsWebAuthn: vi.fn(), startRegistration: vi.fn() }));
vi.mock("@simplewebauthn/browser", () => webauthn);

import { PasskeyOffer } from "./PasskeyOffer";
import { readOfferState } from "@/lib/auth/passkey-offer";

const HOST = "bondi-admin.mark8ly.com";
const begin = { ok: true, data: { challengeId: "ch", options: { challenge: "x" } } };

beforeEach(() => {
  webauthn.browserSupportsWebAuthn.mockReturnValue(true);
  actions.listPasskeysAction.mockResolvedValue({ ok: true, data: { eligible: true, passkeys: [] } });
  actions.clearPasskeyOffer.mockResolvedValue(undefined);
});

afterEach(() => {
  vi.clearAllMocks();
  localStorage.clear();
});

const card = () => screen.findByText("Sign in faster next time");

describe("PasskeyOffer", () => {
  it("clears the offer cookie once shown", async () => {
    render(<PasskeyOffer offered host={HOST} />);
    await card();
    expect(actions.clearPasskeyOffer).toHaveBeenCalled();
  });

  it("Not now records a dismissal and hides", async () => {
    render(<PasskeyOffer offered host={HOST} />);
    await card();
    await userEvent.click(screen.getByRole("button", { name: "Not now" }));
    expect(screen.queryByText("Sign in faster next time")).toBeNull();
    expect(readOfferState().dismissals).toBe(1);
  });

  it("Set up registers and marks done", async () => {
    actions.beginPasskeyRegistration.mockResolvedValue(begin);
    webauthn.startRegistration.mockResolvedValue({ id: "cred" });
    actions.finishPasskeyRegistration.mockResolvedValue({ ok: true, data: { id: "p1", name: "Mac" } });
    render(<PasskeyOffer offered host={HOST} />);
    await card();
    await userEvent.click(screen.getByRole("button", { name: "Set up" }));
    await screen.findByText("Passkey added.");
    expect(webauthn.startRegistration).toHaveBeenCalledWith({ optionsJSON: { challenge: "x" } });
    expect(actions.finishPasskeyRegistration).toHaveBeenCalledWith({ challengeId: "ch", credential: { id: "cred" } });
    expect(readOfferState().done).toBe(true);
    await userEvent.click(screen.getByRole("button", { name: "Close" }));
    expect(screen.queryByText("Passkey added.")).toBeNull();
  });

  it("already-on-device message", async () => {
    actions.beginPasskeyRegistration.mockResolvedValue(begin);
    webauthn.startRegistration.mockRejectedValue(Object.assign(new Error("previously registered"), { name: "InvalidStateError" }));
    render(<PasskeyOffer offered host={HOST} />);
    await card();
    await userEvent.click(screen.getByRole("button", { name: "Set up" }));
    await screen.findByText("You already have a passkey on this device.");
    expect(readOfferState().done).toBe(true);
    expect(actions.finishPasskeyRegistration).not.toHaveBeenCalled();
  });

  it("hides silently when the server wants a fresh sign-in", async () => {
    actions.beginPasskeyRegistration.mockResolvedValue({ ok: false, code: "reauthentication_required", message: "x" });
    render(<PasskeyOffer offered host={HOST} />);
    await card();
    await userEvent.click(screen.getByRole("button", { name: "Set up" }));
    await waitFor(() => expect(screen.queryByText("Sign in faster next time")).toBeNull());
    expect(webauthn.startRegistration).not.toHaveBeenCalled();
  });

  it.each([
    ["begin", () => actions.beginPasskeyRegistration.mockRejectedValue(new Error("network"))],
    [
      "finish",
      () => {
        actions.beginPasskeyRegistration.mockResolvedValue(begin);
        webauthn.startRegistration.mockResolvedValue({ id: "cred" });
        actions.finishPasskeyRegistration.mockRejectedValue(new Error("network"));
      },
    ],
  ])("a %s that throws shows a message and re-enables the buttons", async (_, arrange) => {
    arrange();
    render(<PasskeyOffer offered host={HOST} />);
    await card();
    await userEvent.click(screen.getByRole("button", { name: "Set up" }));
    await screen.findByText("Something went wrong. Try again later.");
    expect(screen.getByRole("button", { name: "Set up" })).toBeEnabled();
    expect(screen.getByRole("button", { name: "Not now" })).toBeEnabled();
  });

  it("a cancelled ceremony goes back to the offer without a message", async () => {
    actions.beginPasskeyRegistration.mockResolvedValue(begin);
    webauthn.startRegistration.mockRejectedValue(Object.assign(new Error("cancelled"), { name: "NotAllowedError" }));
    render(<PasskeyOffer offered host={HOST} />);
    await card();
    await userEvent.click(screen.getByRole("button", { name: "Set up" }));
    await waitFor(() => expect(screen.getByRole("button", { name: "Set up" })).toBeEnabled());
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.getByRole("button", { name: "Not now" })).toBeEnabled();
  });

  it("not shown for an ineligible account", async () => {
    actions.listPasskeysAction.mockResolvedValue({ ok: true, data: { eligible: false, passkeys: [] } });
    render(<PasskeyOffer offered host={HOST} />);
    await waitFor(() => expect(actions.listPasskeysAction).toHaveBeenCalled());
    expect(screen.queryByText("Sign in faster next time")).toBeNull();
  });

  it("not shown on a custom admin domain", async () => {
    render(<PasskeyOffer offered host="admin.bondibakery.com.au" />);
    await waitFor(() => expect(actions.clearPasskeyOffer).toHaveBeenCalled());
    expect(actions.listPasskeysAction).not.toHaveBeenCalled();
    expect(screen.queryByText("Sign in faster next time")).toBeNull();
  });

  it("not shown without WebAuthn, after a recent dismissal, or without the cookie", async () => {
    webauthn.browserSupportsWebAuthn.mockReturnValue(false);
    const { unmount } = render(<PasskeyOffer offered host={HOST} />);
    await waitFor(() => expect(actions.clearPasskeyOffer).toHaveBeenCalled());
    unmount();
    webauthn.browserSupportsWebAuthn.mockReturnValue(true);
    localStorage.setItem("m8.passkeyOffer.v1", JSON.stringify({ dismissals: 1, lastDismissedAt: new Date().toISOString(), done: false }));
    render(<PasskeyOffer offered host={HOST} />).unmount();
    render(<PasskeyOffer offered={false} host={HOST} />);
    expect(actions.listPasskeysAction).not.toHaveBeenCalled();
  });
});
