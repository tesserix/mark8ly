import { afterEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import { AssistedSetupClient } from "./AssistedSetupClient";
import { skipProduct } from "./AISetupCheck";
import type { AssistedRequest, SetupPlan } from "@/lib/assistedOnboarding";

const plan: SetupPlan = {
  categories: [{ code: "shirts", name: "Shirts" }],
  products: [
    { code: "blue", title: "Blue shirt", category: "shirts", variants: [{ sku: "B-1", price: "10" }] },
    { code: "red", title: "Red shirt", category: "shirts", variants: [{ sku: "R-1", price: "" }] },
  ],
  warehouses: [{ name: "Main", line1: "1 St", city: "Sydney", country: "AU", phone: "0400" }],
  stock: [{ sku: "B-1", warehouse: "Main", qty: 3 }, { sku: "R-1", warehouse: "Main", qty: 1 }],
  discounts: [],
  issues: [{ sheet: "Variants", row: 3, message: "R-1 has no price", ref: "red" }],
};

function base(over: Partial<AssistedRequest>): AssistedRequest {
  return { status: "none", note: "", files_archived: false, files_deleted: false, files: [], ai_enabled: true, ...over };
}

/** Serves GET with `body`; records other calls and answers them with `after` (or body). */
function stub(body: AssistedRequest, after?: AssistedRequest) {
  const calls: { method: string; url: string; body?: string }[] = [];
  let current = body;
  vi.stubGlobal("fetch", vi.fn(async (url: string, init?: RequestInit) => {
    const method = init?.method ?? "GET";
    if (method !== "GET") {
      calls.push({ method, url, body: init?.body as string | undefined });
      if (after) current = after;
    }
    return new Response(JSON.stringify({ data: current }), { status: 200 });
  }));
  return calls;
}

afterEach(() => vi.unstubAllGlobals());

describe("AI setup", () => {
  it("offers the AI upload when enabled, and the person route as a fallback", async () => {
    stub(base({}));
    render(<AssistedSetupClient storeId="s1" editable />);
    expect(await screen.findByRole("heading", { name: "Your product files" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Read my files" })).toBeDisabled();
    expect(screen.getByText(/Photos stay on our servers and are not sent to AI/)).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "1. Download the workbook" })).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Ask our team instead" }));
    expect(screen.getByRole("button", { name: "Send to our team" })).toBeInTheDocument();
  });

  it("keeps today's staff form when AI is off", async () => {
    stub(base({ ai_enabled: false }));
    render(<AssistedSetupClient storeId="s1" editable />);
    expect(await screen.findByRole("heading", { name: "4. Send to our team" })).toBeInTheDocument();
  });

  it("starts reading with consent and the seller's answers", async () => {
    const uploaded = { id: "f1", relative_path: "data/Shopify export.csv", content_type: "text/csv", size_bytes: 100, uploaded_at: "2026-12-28T00:00:00Z" };
    const calls = stub(base({ status: "draft", kind: "ai", files: [uploaded] }));
    render(<AssistedSetupClient storeId="s1" editable />);
    expect(await screen.findByText(/read by AI/)).toBeInTheDocument();
    await userEvent.type(screen.getByLabelText("Your current website"), "https://old.example");
    await userEvent.click(screen.getByRole("checkbox", { name: /read them with AI/ }));
    await userEvent.click(screen.getByRole("button", { name: "Read my files" }));
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(calls[0].url).toBe("/api/admin/stores/s1/assisted-onboarding/ai/start");
    expect(JSON.parse(calls[0].body!)).toMatchObject({ consent: true, about: { site_url: "https://old.example" } });
  });

  it("shows reading progress", async () => {
    stub(base({ status: "reading", kind: "ai", ai: { about: {}, progress: "Reading your files" } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    expect(await screen.findByRole("status")).toHaveTextContent("Reading your files");
  });

  it("shows the reading steps, with the part being matched", async () => {
    stub(base({ status: "reading", kind: "ai", ai: { about: {}, progress: "Matching your products (part 2 of 5)" } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    const steps = within(await screen.findByRole("list", { name: "What we are doing" })).getAllByRole("listitem");
    expect(steps.map((s) => s.textContent)).toEqual([
      "✓ Reading your files (done)",
      "● Matching your products (part 2 of 5)",
      "○ Writing your pages and search descriptions",
    ]);
    expect(steps[1]).toHaveAttribute("aria-current", "step");
  });

  it("lists rows needing attention first, blocks Create, and uses the shared Select", async () => {
    stub(base({ status: "ready_to_check", kind: "ai", ai: { about: {}, plan } }));
    const { container } = render(<AssistedSetupClient storeId="s1" editable />);
    const table = await screen.findByRole("table");
    const rows = within(table).getAllByRole("row").slice(1);
    expect(rows[0]).toHaveTextContent("Red shirt");
    expect(rows[0]).toHaveTextContent("R-1 has no price");
    expect(screen.getByRole("button", { name: "Create my store" })).toBeDisabled();
    expect(screen.getByText("1 item needs your attention first")).toBeInTheDocument();
    expect(screen.getAllByRole("combobox", { name: /Category for/ })).toHaveLength(2);
    expect(container.querySelector("select")).toBeNull();
  });

  it("shows the check step when a saved run has null lists (first dev run's shape)", async () => {
    const nulls = { categories: null, products: [{ code: "tote", title: "Canvas tote", variants: null }], warehouses: null, stock: null, discounts: null } as unknown as SetupPlan;
    stub(base({ status: "ready_to_check", kind: "ai", ai: { about: {}, plan: nulls } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    const table = await screen.findByRole("table");
    expect(table).toHaveTextContent("Canvas tote");
    expect(table).toHaveTextContent("0 variants");
  });

  it("skipping a row saves the plan without it or its stock", async () => {
    const calls = stub(base({ status: "ready_to_check", kind: "ai", ai: { about: {}, plan } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    await userEvent.click(await screen.findByRole("button", { name: "Skip Red shirt" }));
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(calls[0]).toMatchObject({ method: "PUT", url: "/api/admin/stores/s1/assisted-onboarding/ai/plan" });
    const sent = JSON.parse(calls[0].body!) as SetupPlan;
    expect(sent.products!.map((p) => p.code)).toEqual(["blue"]);
    expect(sent.stock!.map((s) => s.sku)).toEqual(["B-1"]);
  });

  it("the seller can fill in a warehouse address the files did not have", async () => {
    const noAddress = { ...plan, warehouses: [{ name: "Main warehouse", line1: "", city: "", country: "BE" }] } as SetupPlan;
    const calls = stub(base({ status: "ready_to_check", kind: "ai", ai: { about: {}, plan: noAddress } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    await userEvent.click(await screen.findByRole("tab", { name: /Warehouses/ }));
    await userEvent.type(screen.getByRole("textbox", { name: "Address for Main warehouse" }), "Veldstraat 1");
    await userEvent.tab();
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(JSON.parse(calls[0].body!).warehouses[0]).toMatchObject({ name: "Main warehouse", line1: "Veldstraat 1", country: "BE" });
    for (const f of ["City", "Postcode", "Phone"]) expect(screen.getByRole("textbox", { name: `${f} for Main warehouse` })).toBeInTheDocument();
  });

  it("tabbing through the warehouse fields keeps focus and keeps every field", async () => {
    const noAddress = { ...plan, warehouses: [{ name: "Main warehouse", line1: "", city: "", country: "BE" }] } as SetupPlan;
    const calls = stub(base({ status: "ready_to_check", kind: "ai", ai: { about: {}, plan: noAddress } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    await userEvent.click(await screen.findByRole("tab", { name: /Warehouses/ }));
    await userEvent.type(screen.getByRole("textbox", { name: "Address for Main warehouse" }), "Veldstraat 1");
    await userEvent.tab();
    const city = screen.getByRole("textbox", { name: "City for Main warehouse" });
    expect(city).toHaveFocus();
    await userEvent.type(city, "Gent");
    await userEvent.tab();
    await waitFor(() => expect(calls).toHaveLength(2));
    expect(JSON.parse(calls[1].body!).warehouses[0]).toMatchObject({ line1: "Veldstraat 1", city: "Gent" });
  });

  it("names the warehouse in an error, not a spreadsheet row the seller never saw", async () => {
    const issues = [
      { sheet: "Warehouses", row: 2, message: "contact phone is required", ref: "Main warehouse" },
      { sheet: "Warehouses", message: "add at least one warehouse to use the Stock tab" },
    ];
    stub(base({ status: "ready_to_check", kind: "ai", ai: { about: {}, plan: { ...plan, issues } as SetupPlan } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    const summary = await screen.findByRole("region", { name: "Needs your attention" });
    expect(summary).toHaveTextContent("Warehouses, Main warehouse: contact phone is required");
    expect(summary).toHaveTextContent("Warehouses: add at least one warehouse to use the Stock tab");
    expect(summary).not.toHaveTextContent(/row \d/);
  });

  it("fixing a price saves on Enter", async () => {
    const calls = stub(base({ status: "ready_to_check", kind: "ai", ai: { about: {}, plan } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    const price = await screen.findByRole("textbox", { name: "Price for Red shirt" });
    await userEvent.type(price, "12.50{Enter}");
    await waitFor(() => expect(calls.length).toBeGreaterThan(0));
    const sent = JSON.parse(calls[0].body!) as SetupPlan;
    expect(sent.products!.find((p) => p.code === "red")!.variants[0].price).toBe("12.50");
  });

  it("shows the counts when done", async () => {
    stub(base({ status: "completed", kind: "ai", ai: { about: {}, plan, report: { Failed: 0, Steps: [{ step: "products", created: 2, already_there: 0 }, { step: "warehouses", created: 0, already_there: 0 }, { step: "seo", created: 2, already_there: 0 }] } } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    expect(await screen.findByRole("heading", { name: "Your catalogue is ready" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "payments" })).toHaveAttribute("href", "/settings/payments");
    expect(screen.queryByText("warehouses")).toBeNull();
    expect(screen.getByText("Search descriptions")).toBeInTheDocument();
  });

  it("after a finished run the seller can add more from new files", async () => {
    stub(base({ status: "completed", kind: "ai", ai: { about: {}, plan, report: { Failed: 0, Steps: [{ step: "products", created: 2, already_there: 0 }] } } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    await userEvent.click(await screen.findByRole("button", { name: "Add more from files" }));
    expect(await screen.findByRole("button", { name: "Choose files" })).toBeInTheDocument();
    expect(screen.getByText(/only adds what is missing/)).toBeInTheDocument();
  });

  it("a failed run offers retry and start over", async () => {
    stub(base({ status: "failed", kind: "ai", ai: { about: {}, error: "Our AI service is busy." } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    expect(await screen.findByRole("alert")).toHaveTextContent("Our AI service is busy.");
    expect(screen.getByRole("button", { name: "Try again" })).toBeEnabled();
    expect(screen.getByRole("button", { name: "Start over with new files" })).toBeEnabled();
  });
});

describe("Pages & SEO step", () => {
  const clean: SetupPlan = { ...plan, products: [plan.products![0]], stock: [plan.stock![0]], issues: [] };
  const pages = {
    pages: [
      { slug: "returns", title: "Returns", body: "Return within [number of days].", status: "draft" as const, exists: true, source: "ai" as const },
      { slug: "faq", title: "FAQ", body: "## Shipping\nWe ship fast.", status: "draft" as const, source: "ai" as const },
    ],
    store_seo: { title: "Acme", description: "Hand-made bags from Sydney." },
    product_seo: { blue: { title: "Blue shirt", description: "Soft" } },
  };

  it("goes from the check to the pages, which are drafts the seller must decide", async () => {
    stub(base({ status: "ready_to_check", kind: "ai", ai: { about: {}, plan: clean, pages } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    expect(screen.queryByRole("button", { name: "Create my store" })).toBeNull();
    await userEvent.click(await screen.findByRole("button", { name: "Next: pages and SEO" }));
    expect(screen.getByText(/not legal advice/)).toBeInTheDocument();
    expect(screen.getAllByText("AI draft")).toHaveLength(2);
    expect(screen.getByText(/You already have a return policy/)).toBeInTheDocument();
    expect(screen.getByText("Hand-made bags from Sydney.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Create my store" })).toBeDisabled();
    expect(screen.getByText("2 pages to approve or skip")).toBeInTheDocument();
  });

  it("approving, replacing, editing and skipping save each page", async () => {
    const calls = stub(base({ status: "ready_to_check", kind: "ai", ai: { about: {}, plan: clean, pages } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    await userEvent.click(await screen.findByRole("button", { name: "Next: pages and SEO" }));
    await userEvent.click(screen.getByRole("checkbox", { name: "Replace my return policy" }));
    await userEvent.click(screen.getByRole("button", { name: "Approve Returns" }));
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(calls[0]).toMatchObject({ method: "PUT", url: "/api/admin/stores/s1/assisted-onboarding/ai/pages" });
    expect(JSON.parse(calls[0].body!)).toEqual({ pages: [{ slug: "returns", status: "approved", replace: true, title: "Returns", body: "Return within [number of days]." }] });

    await userEvent.click(screen.getByRole("button", { name: "Edit FAQ" }));
    const body = screen.getByRole("textbox", { name: "Text of FAQ" });
    await userEvent.clear(body);
    await userEvent.type(body, "Ask us anything.");
    await userEvent.click(screen.getByRole("button", { name: "Save and approve FAQ" }));
    await waitFor(() => expect(calls).toHaveLength(2));
    expect(JSON.parse(calls[1].body!).pages[0]).toMatchObject({ slug: "faq", status: "approved", body: "Ask us anything." });
  });

  it("ticking Replace on an approved page saves it", async () => {
    const approved = { ...pages, pages: [{ ...pages.pages[0], status: "approved" as const }, pages.pages[1]] };
    const calls = stub(base({ status: "ready_to_check", kind: "ai", ai: { about: {}, plan: clean, pages: approved } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    await userEvent.click(await screen.findByRole("button", { name: "Next: pages and SEO" }));
    await userEvent.click(screen.getByRole("checkbox", { name: "Replace my return policy" }));
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(JSON.parse(calls[0].body!).pages[0]).toMatchObject({ slug: "returns", status: "approved", replace: true });
  });

  it("Create is enabled once every page is approved or skipped", async () => {
    const decided = { ...pages, pages: [{ ...pages.pages[0], status: "skipped" as const }, { ...pages.pages[1], status: "approved" as const }] };
    stub(base({ status: "ready_to_check", kind: "ai", ai: { about: {}, plan: clean, pages: decided } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    await userEvent.click(await screen.findByRole("button", { name: "Next: pages and SEO" }));
    expect(screen.getByRole("button", { name: "Create my store" })).toBeEnabled();
    expect(screen.getByText("Skipped")).toBeInTheDocument();
  });
});

describe("skipProduct", () => {
  it("drops the product and only its stock", () => {
    const out = skipProduct(plan, "blue");
    expect(out.products!.map((p) => p.code)).toEqual(["red"]);
    expect(out.stock).toEqual([{ sku: "R-1", warehouse: "Main", qty: 1 }]);
  });
});
