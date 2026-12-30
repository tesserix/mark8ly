import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";

import { AssistedSetupEntry } from "./AssistedSetupEntry";

describe("AssistedSetupEntry", () => {
  it.each(["none", "draft"] as const)("offers help when status is %s", (status) => {
    render(<AssistedSetupEntry status={status} />);
    expect(screen.getByText("Ask us to set it up")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Get help setting up" })).toHaveAttribute("href", "/support/assisted-setup");
  });

  it.each([
    ["requested", "Setup request sent"],
    ["in_progress", "Setup in progress"],
    ["completed", "Setup completed"],
  ] as const)("shows the %s status instead of the offer", (status, title) => {
    render(<AssistedSetupEntry status={status} />);
    expect(screen.getByText(title)).toBeInTheDocument();
    expect(screen.queryByText("Ask us to set it up")).toBeNull();
    expect(screen.getByRole("link", { name: "View request" })).toHaveAttribute("href", "/support/assisted-setup");
  });

  it.each(["none", "draft", "abandoned"] as const)("offers setup from files when AI is on and status is %s", (status) => {
    render(<AssistedSetupEntry status={status} aiEnabled />);
    expect(screen.getByText("Already selling somewhere? Bring it all over in minutes")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Set up from your files" })).toHaveAttribute("href", "/support/assisted-setup");
  });

  it.each([
    ["reading", "Reading your files"],
    ["ready_to_check", "Your products are ready to check"],
    ["creating", "Creating your store"],
    ["failed", "Your setup needs another try"],
  ] as const)("shows the AI %s status", (status, title) => {
    render(<AssistedSetupEntry status={status} aiEnabled />);
    expect(screen.getByText(title)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Continue setup" })).toHaveAttribute("href", "/support/assisted-setup");
  });

  it("after an AI run, offers the next steps instead of a team request", () => {
    render(<AssistedSetupEntry status="completed" aiEnabled ai runsLeft={2} />);
    expect(screen.getByText("Your store is set up")).toBeInTheDocument();
    expect(screen.queryByText("Setup completed")).toBeNull();
    expect(screen.getByRole("link", { name: "Add photos" })).toHaveAttribute("href", "/products/photos");
    expect(screen.getByRole("link", { name: "Add more from a spreadsheet (2 runs left)" })).toHaveAttribute("href", "/support/assisted-setup");
    expect(screen.getByRole("link", { name: "Edit your pages" })).toHaveAttribute("href", "/settings/pages");
  });

  it("after the last AI run, points to adding products by hand", () => {
    render(<AssistedSetupEntry status="completed" aiEnabled ai runsLeft={0} />);
    expect(screen.getByRole("link", { name: "Add a product" })).toHaveAttribute("href", "/products/new");
    expect(screen.queryByRole("link", { name: /spreadsheet/ })).toBeNull();
  });
});
