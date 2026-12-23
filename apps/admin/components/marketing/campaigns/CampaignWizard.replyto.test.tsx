import { describe, it, expect, vi } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), refresh: vi.fn() }) }));
vi.mock("next/dynamic", () => ({ default: () => () => null }));

import { CampaignWizard } from "./CampaignWizard";

function toSchedule(replyTo: string | null) {
  render(<CampaignWizard storeId="s" segments={[]} replyTo={replyTo} />);
  fireEvent.change(screen.getByLabelText("Campaign name"), { target: { value: "Test" } });
  fireEvent.click(screen.getByRole("button", { name: "Next" }));
  fireEvent.click(screen.getByRole("button", { name: /Announce a sale/ }));
  fireEvent.click(screen.getByRole("button", { name: "Next" }));
}

describe("CampaignWizard reply-to", () => {
  it("shows where replies go", () => {
    toSchedule("help@shop.example");
    expect(screen.getByText("help@shop.example")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Send now" }).hasAttribute("disabled")).toBe(false);
  });

  it("blocks sending until a support email is set, but allows a draft", () => {
    toSchedule("");
    expect(screen.getByRole("link", { name: "Add support email" }).getAttribute("href")).toBe("/settings/themes?tab=identity");
    expect(screen.getByRole("button", { name: "Send now" }).hasAttribute("disabled")).toBe(true);
    expect(screen.getByRole("button", { name: "Save as draft" }).hasAttribute("disabled")).toBe(false);
  });

  it("leaves sending to the server when branding couldn't load", () => {
    toSchedule(null);
    expect(screen.queryByText(/Replies go to/)).toBeNull();
    expect(screen.getByRole("button", { name: "Send now" }).hasAttribute("disabled")).toBe(false);
  });
});
