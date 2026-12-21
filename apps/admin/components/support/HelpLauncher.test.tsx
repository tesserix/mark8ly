import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

let pathname = "/dashboard";
vi.mock("next/navigation", () => ({ usePathname: () => pathname }));

const currentChatAction = vi.fn();
vi.mock("@/app/(admin)/support/chat/actions", () => ({ currentChatAction: () => currentChatAction() }));

// The real chat opens an EventSource; the stub proves when it is mounted.
vi.mock("./SupportChat", () => ({ SupportChat: () => <div data-testid="support-chat" /> }));

const config = vi.hoisted(() => ({ supportChatEnabled: true, platformSupportEnabled: false }));
vi.mock("@/lib/config", () => ({ publicConfig: config }));

import { HelpLauncher } from "./HelpLauncher";

function stubSetup(completed: number, total = 6) {
  const fetch = vi.fn(async () => new Response(JSON.stringify({ completed_steps: completed, total_steps: total }), { status: 200 }));
  vi.stubGlobal("fetch", fetch);
  return fetch;
}

beforeEach(() => {
  config.supportChatEnabled = true;
  pathname = "/dashboard";
  currentChatAction.mockReset();
  currentChatAction.mockResolvedValue({ ok: true, data: { chat: null, messages: [] } });
});
afterEach(() => vi.unstubAllGlobals());

describe("HelpLauncher", () => {
  it("opens with a click, closes with Escape and returns focus to the button", async () => {
    stubSetup(6);
    render(<HelpLauncher role="owner" storeId="s1" />);
    const button = screen.getByRole("button", { name: "Help" });
    expect(button).toHaveAttribute("aria-expanded", "false");

    await userEvent.click(button);
    expect(button).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByRole("button", { name: "Chat with us" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Raise a ticket" })).toHaveAttribute("href", "/support/tickets/new");
    expect(screen.getByRole("link", { name: "Help articles" })).toHaveAttribute("href", "/support/help");
    expect(screen.getByRole("link", { name: "Suggest a feature" })).toHaveAttribute("href", "/support/tickets/new?type=feature");

    await userEvent.click(screen.getByRole("button", { name: "Chat with us" }));
    await userEvent.keyboard("{Escape}");
    expect(button).toHaveAttribute("aria-expanded", "false");
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(button).toHaveFocus();
  });

  it("closes on a second click of the button", async () => {
    stubSetup(6);
    render(<HelpLauncher role="owner" storeId="s1" />);
    const button = screen.getByRole("button", { name: "Help" });
    await userEvent.click(button);
    await userEvent.click(button);
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("shows Help with setup only while setup is incomplete", async () => {
    stubSetup(3);
    render(<HelpLauncher role="owner" storeId="s1" />);
    await userEvent.click(screen.getByRole("button", { name: "Help" }));
    expect(await screen.findByRole("link", { name: "Help with setup" })).toHaveAttribute("href", "/support/assisted-setup");
  });

  it("hides Help with setup once every step is done", async () => {
    const fetch = stubSetup(6);
    render(<HelpLauncher role="owner" storeId="s1" />);
    await userEvent.click(screen.getByRole("button", { name: "Help" }));
    await waitFor(() => expect(fetch).toHaveBeenCalledWith("/api/admin/stores/s1/setup-progress", { cache: "no-store" }));
    expect(screen.queryByRole("link", { name: "Help with setup" })).not.toBeInTheDocument();
  });

  it("never offers setup to a viewer, and sends them to the ticket list", async () => {
    const fetch = stubSetup(0);
    render(<HelpLauncher role="viewer" storeId="s1" />);
    await userEvent.click(screen.getByRole("button", { name: "Help" }));
    expect(screen.getByRole("link", { name: "Raise a ticket" })).toHaveAttribute("href", "/support/tickets");
    expect(screen.queryByRole("link", { name: "Help with setup" })).not.toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Suggest a feature" })).not.toBeInTheDocument();
    expect(fetch).not.toHaveBeenCalled();
  });

  it.each(["/sell", "/support/chat"])("is hidden on %s", (path) => {
    pathname = path;
    render(<HelpLauncher role="owner" storeId="s1" />);
    expect(screen.queryByRole("button", { name: "Help" })).not.toBeInTheDocument();
  });

  it("is hidden for a cashier", () => {
    render(<HelpLauncher role="cashier" storeId="s1" />);
    expect(screen.queryByRole("button", { name: "Help" })).not.toBeInTheDocument();
  });

  it("loads and mounts the chat only once Chat with us is chosen", async () => {
    stubSetup(6);
    currentChatAction.mockResolvedValue({ ok: true, data: { chat: null, messages: [] } });
    render(<HelpLauncher role="viewer" storeId="s1" />);
    await userEvent.click(screen.getByRole("button", { name: "Help" }));
    expect(currentChatAction).not.toHaveBeenCalled();
    expect(screen.queryByTestId("support-chat")).not.toBeInTheDocument();

    await userEvent.click(screen.getByRole("button", { name: "Chat with us" }));
    expect(await screen.findByTestId("support-chat")).toBeInTheDocument();
    expect(currentChatAction).toHaveBeenCalledTimes(1);
    expect(screen.getByRole("link", { name: "Open full page" })).toHaveAttribute("href", "/support/chat");
  });

  it("says so when chat is unavailable", async () => {
    stubSetup(6);
    currentChatAction.mockResolvedValue({ ok: false, code: "unavailable", message: "x" });
    render(<HelpLauncher role="viewer" storeId="s1" />);
    await userEvent.click(screen.getByRole("button", { name: "Help" }));
    await userEvent.click(screen.getByRole("button", { name: "Chat with us" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(/unavailable/);
    expect(screen.queryByTestId("support-chat")).not.toBeInTheDocument();
  });

  it("keeps the button without chat when live chat is switched off", async () => {
    config.supportChatEnabled = false;
    stubSetup(0);
    render(<HelpLauncher role="owner" storeId="s1" />);
    await userEvent.click(screen.getByRole("button", { name: "Help" }));
    expect(screen.queryByRole("button", { name: "Chat with us" })).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Raise a ticket" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Help articles" })).toBeInTheDocument();
  });
});
