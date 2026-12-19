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
    ["changes_requested", { requested_at: "2026-12-20T10:00:00Z" }, "Accepted · setting up your store", /^Sent .* · our team is making your changes$/],
    ["ready_for_review", { requested_at: "2026-12-20T10:00:00Z" }, "Review", /^Ready for your review$/],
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
    expect(items[2]).toHaveTextContent("Review");
    expect(items[2]).toHaveTextContent("(done)");
    expect(items[3]).not.toHaveTextContent("(done)");
  });
});

describe("AssistedSetupClient (owner review)", () => {
  const review: Partial<AssistedRequest> = {
    status: "ready_for_review", id: "r1", requested_at: "2026-12-01T10:00:00Z", auto_approve_at: "2026-12-08T10:00:00Z",
    change_requests: [], change_rounds_used: 0, change_rounds_allowed: 2,
  };

  function stubReview(over: Partial<AssistedRequest>, after: Partial<AssistedRequest> = {}) {
    const calls: { url: string; init?: RequestInit }[] = [];
    let current = { status: "none", note: "", files_archived: false, files_deleted: false, files: [], ...review, ...over } as AssistedRequest;
    vi.stubGlobal("fetch", vi.fn(async (url: string, init?: RequestInit) => {
      calls.push({ url, init });
      if (init?.method === "POST") current = { ...current, ...after };
      return new Response(JSON.stringify({ data: current }), { status: 200 });
    }));
    return calls;
  }

  it("shows Approve, Request changes, the rounds left and the auto-approve date", async () => {
    stubReview({});
    render(<AssistedSetupClient storeId="s1" editable />);
    expect(await screen.findByRole("button", { name: "Approve" })).toBeEnabled();
    expect(screen.getByRole("button", { name: "Request changes" })).toBeEnabled();
    expect(screen.getByText("2 of 2 change requests left")).toBeInTheDocument();
    expect(screen.getByText("Auto-approves on 8 Dec 2026")).toBeInTheDocument();
  });

  it("approves after confirmation", async () => {
    const calls = stubReview({}, { status: "completed", completed_at: "2026-12-02T10:00:00Z" });
    render(<AssistedSetupClient storeId="s1" editable />);
    await userEvent.click(await screen.findByRole("button", { name: "Approve" }));
    await userEvent.click(within(await screen.findByRole("alertdialog")).getByRole("button", { name: "Approve" }));
    await waitFor(() => expect(calls.some((c) => c.url.endsWith("/assisted-onboarding/approve") && c.init?.method === "POST")).toBe(true));
    expect(await screen.findByText(/^Complete /)).toBeInTheDocument();
  });

  it("sends a short change note", async () => {
    const calls = stubReview({}, { status: "changes_requested", change_rounds_used: 1 });
    render(<AssistedSetupClient storeId="s1" editable />);
    await userEvent.click(await screen.findByRole("button", { name: "Request changes" }));
    const box = screen.getByRole("textbox", { name: "What should we change?" });
    expect(box).toHaveAttribute("maxLength", "500");
    expect(screen.getByRole("button", { name: "Send changes" })).toBeDisabled();
    await userEvent.type(box, "Use the blue logo");
    await userEvent.click(screen.getByRole("button", { name: "Send changes" }));
    await waitFor(() => {
      const post = calls.find((c) => c.url.endsWith("/assisted-onboarding/request-changes"));
      expect(post?.init?.body).toBe(JSON.stringify({ note: "Use the blue logo" }));
    });
    expect(await screen.findByText(/our team is making your changes/)).toBeInTheDocument();
  });

  it("offers support instead once both change requests are used", async () => {
    stubReview({ change_rounds_used: 2, change_requests: [{ note: "a", at: "x" }, { note: "b", at: "y" }] });
    render(<AssistedSetupClient storeId="s1" editable />);
    expect(await screen.findByRole("button", { name: "Request changes" })).toBeDisabled();
    expect(screen.getByText("0 of 2 change requests left")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Contact support" })).toHaveAttribute("href", "/support/platform");
    expect(screen.getByRole("button", { name: "Approve" })).toBeEnabled();
  });

  it("keeps the review buttons disabled for read-only users", async () => {
    stubReview({});
    render(<AssistedSetupClient storeId="s1" editable={false} />);
    expect(await screen.findByRole("button", { name: "Approve" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Request changes" })).toBeDisabled();
  });
});
