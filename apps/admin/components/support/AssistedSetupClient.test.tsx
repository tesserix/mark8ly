import { afterEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import { AssistedSetupClient } from "./AssistedSetupClient";
import type { AssistedRequest, AssistedStatus } from "@/lib/assistedOnboarding";

function stubRequest(over: Partial<AssistedRequest>) {
  const body: AssistedRequest = { status: "none", note: "", files_archived: false, files_deleted: false, files: [], ...over };
  vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({ data: body }), { status: 200 })));
}

afterEach(() => vi.unstubAllGlobals());

describe("AssistedSetupClient (open form)", () => {
  it("shows the short retention line and toggles the Details disclosure", async () => {
    stubRequest({});
    render(<AssistedSetupClient storeId="s1" editable />);
    expect(await screen.findByText("Your files are deleted 60 days after setup is complete.")).toBeInTheDocument();

    const btn = screen.getByRole("button", { name: "Details" });
    expect(btn).toHaveAttribute("aria-expanded", "false");
    expect(screen.queryByText(/only the Mark8ly pre-sales and support team/i)).not.toBeInTheDocument();

    await userEvent.click(btn);
    expect(btn).toHaveAttribute("aria-expanded", "true");
    const region = document.getElementById(btn.getAttribute("aria-controls")!)!;
    expect(region).toHaveTextContent(/only the Mark8ly pre-sales and support team/i);
    expect(region).toHaveTextContent(/team access ends/i);
    expect(region).toHaveTextContent(/kept for 30 days/i);
    expect(region).toHaveTextContent(/archived for the following 30 days/i);
    expect(region).toHaveTextContent(/permanently deleted/i);
    expect(region).toHaveTextContent(/Drafts you never send are deleted after 30 days of inactivity/i);

    await userEvent.click(btn);
    expect(btn).toHaveAttribute("aria-expanded", "false");
  });

  it("uses short step headings, the one-line warning and the consent text", async () => {
    stubRequest({});
    render(<AssistedSetupClient storeId="s1" editable />);
    await screen.findByText(/deleted 60 days/);
    for (const h of ["1. Download the workbook", "2. Upload your workbook", "3. Upload your photos folder", "4. Send to our team"]) {
      expect(screen.getByRole("heading", { name: h })).toBeInTheDocument();
    }
    expect(screen.getByText(/Do not include payment or bank details, card numbers, passwords or API keys/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "mark8ly-onboarding-template.xlsx" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "mark8ly-onboarding-example.xlsx" })).toBeInTheDocument();
    const consent = screen.getByRole("checkbox").closest("label")!;
    expect(consent).toHaveTextContent(/permission to view and download/);
    expect(consent).toHaveTextContent(/30 days after setup is completed/);
    expect(consent).toHaveTextContent(/archived 30 more days/);
    expect(consent).toHaveTextContent(/permanently deleted/);
  });
});

describe("AssistedSetupClient (after sending)", () => {
  const cases: [AssistedStatus, Partial<AssistedRequest>, string, RegExp][] = [
    ["requested", { requested_at: "2026-12-20T10:00:00Z" }, "Sent", /^Sent .* · waiting for our team to accept$/],
    ["in_progress", { requested_at: "2026-12-20T10:00:00Z" }, "Accepted · setting up your store", /^Sent .* · in progress$/],
    ["completed", { requested_at: "2026-12-20T10:00:00Z", completed_at: "2026-12-21T10:00:00Z", files_removed_at: "2027-02-18T10:00:00Z" }, "Complete", /^Complete .* · files deleted by .*2027$/],
  ];

  it.each(cases)("%s highlights the right step", async (status, over, current, line) => {
    stubRequest({ status, id: "req-123", ...over });
    render(<AssistedSetupClient storeId="s1" editable />);
    const list = await screen.findByRole("list", { name: "Request progress" });
    const items = within(list).getAllByRole("listitem");
    expect(items.map((i) => i.getAttribute("aria-current"))).toEqual(
      items.map((i) => (i.textContent?.includes(current) ? "step" : null)),
    );
    expect(items.filter((i) => i.getAttribute("aria-current") === "step")).toHaveLength(1);
    expect(screen.getByText(line)).toBeInTheDocument();
    expect(screen.getByText("req-123")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "contact Support" })).toHaveAttribute("href", "/support/platform");
  });

  it("marks earlier steps done with a text label", async () => {
    stubRequest({ status: "completed", id: "r", completed_at: "2026-12-21T10:00:00Z" });
    render(<AssistedSetupClient storeId="s1" editable />);
    const list = await screen.findByRole("list", { name: "Request progress" });
    const items = within(list).getAllByRole("listitem");
    expect(items[0]).toHaveTextContent("(done)");
    expect(items[2]).not.toHaveTextContent("(done)");
  });
});
