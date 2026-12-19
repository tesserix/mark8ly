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
});
