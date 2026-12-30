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
    expect(await screen.findByRole("heading", { name: "Your files" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Read my files" })).toBeDisabled();
    expect(screen.getByText(/photos are matched by name and not sent to AI/i)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Choose files" })).toBeInTheDocument();
    // No folder picker: it made Chrome ask "Upload N files to this site?". Dropping a folder still works.
    expect(screen.queryByRole("button", { name: "Choose a folder" })).toBeNull();
    expect(screen.getByText(/set up from a spreadsheet 3 times\. Adding photos and editing are always free/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Choose photos folder" })).toBeNull();
    expect(screen.getByRole("link", { name: "Download our simple sheet" })).toHaveAttribute("href", "/templates/assisted-onboarding/mark8ly-simple-sheet.xlsx");
    expect(screen.queryByRole("heading", { name: "1. Download the workbook" })).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Ask our team instead" }));
    expect(screen.getByRole("button", { name: "Send to our team" })).toBeInTheDocument();
  });

  it("says how many AI setups the store has left", async () => {
    stub(base({ ai_runs_left: 2 }));
    render(<AssistedSetupClient storeId="s1" editable />);
    expect(await screen.findByText("Uses 1 of your 2 runs left. A run counts once we have read your files.")).toBeInTheDocument();
  });

  it("points to our team once the store has used its AI setups", async () => {
    const uploaded = { id: "f1", relative_path: "data/p.csv", content_type: "text/csv", size_bytes: 100, uploaded_at: "2026-12-28T00:00:00Z" };
    stub(base({ status: "draft", kind: "ai", files: [uploaded], ai_runs_left: 0 }));
    render(<AssistedSetupClient storeId="s1" editable />);
    expect(await screen.findByText(/This store has used its spreadsheet runs/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole("checkbox", { name: /may read my files with AI/ }));
    expect(screen.getByRole("button", { name: "Read my files" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Ask our team instead" })).toBeInTheDocument();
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
    await userEvent.click(screen.getByRole("checkbox", { name: /may read my files with AI/ }));
    await userEvent.click(screen.getByRole("button", { name: "Read my files" }));
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(calls[0].url).toBe("/api/admin/stores/s1/assisted-onboarding/ai/start");
    expect(JSON.parse(calls[0].body!)).toMatchObject({ consent: true, about: { site_url: "https://old.example" } });
  });

  it("lists spreadsheets one by one and photos as one line, and keeps the full consent text one click away", async () => {
    const f = (id: string, relative_path: string) => ({ id, relative_path, content_type: "x", size_bytes: 100, uploaded_at: "2026-12-28T00:00:00Z" });
    stub(base({ status: "draft", kind: "ai", files: [f("f1", "data/catalogue.xlsx"), f("f2", "images/black-tee/1.jpg"), f("f3", "images/cream-tee-1.jpg")] }));
    render(<AssistedSetupClient storeId="s1" editable />);
    const list = await screen.findByRole("list", { name: "Uploaded files" });
    expect(within(list).getAllByRole("listitem").map((li) => li.textContent)).toEqual([
      expect.stringContaining("catalogue.xlsx"),
      expect.stringContaining("2 photos"),
    ]);
    expect(screen.queryByText(/Google Gemini/)).toBeNull();
    await userEvent.click(screen.getByRole("button", { name: "What is sent, and how long we keep it" }));
    expect(screen.getByText(/Google Gemini/)).toBeInTheDocument();
    expect(screen.getByRole("region", { name: "File retention" })).toBeInTheDocument();
  });

  it("asks before uploading without mentioning a request to send", async () => {
    stub(base({}));
    const { container } = render(<AssistedSetupClient storeId="s1" editable />);
    await screen.findByRole("heading", { name: "Your files" });
    await userEvent.upload(container.querySelector('input[type="file"]') as HTMLInputElement, new File(["a,b"], "catalogue.csv", { type: "text/csv" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(dialog).toHaveTextContent("Nothing is read until you press Read my files.");
    expect(dialog).not.toHaveTextContent(/send your request/);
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

  it("leads with a summary and only what needs the seller; everything else is one click away", async () => {
    stub(base({ status: "ready_to_check", kind: "ai", ai: { about: {}, plan, photos: { blue: ["images/blue/1.jpg", "images/blue/2.jpg"] } } }));
    const { container } = render(<AssistedSetupClient storeId="s1" editable />);
    const summary = await screen.findByRole("list", { name: "What we found" });
    expect(summary).toHaveTextContent("2products");
    expect(summary).toHaveTextContent("2photos matched");
    const needs = screen.getByRole("region", { name: "1 thing needs you" });
    const rows = within(needs).getAllByRole("row").slice(1);
    expect(rows).toHaveLength(1);
    expect(rows[0]).toHaveTextContent("R-1 has no price");
    expect(screen.queryByRole("tab", { name: /Warehouses/ })).toBeNull();
    expect(screen.getByRole("button", { name: "Create my store" })).toBeDisabled();
    expect(screen.getByText("1 item needs you")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "See everything" }));
    expect(screen.getByRole("tab", { name: /Warehouses/ })).toBeInTheDocument();
    expect(screen.getAllByRole("combobox", { name: /Category for/ })).toHaveLength(2);
    expect(container.querySelector("select")).toBeNull();
  });

  it("shows the check step when a saved run has null lists (first dev run's shape)", async () => {
    const nulls = { categories: null, products: [{ code: "tote", title: "Canvas tote", variants: null }], warehouses: null, stock: null, discounts: null } as unknown as SetupPlan;
    stub(base({ status: "ready_to_check", kind: "ai", ai: { about: {}, plan: nulls } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    await userEvent.click(await screen.findByRole("button", { name: "See everything" }));
    const table = screen.getByRole("table");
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
    await userEvent.click(await screen.findByRole("button", { name: "See everything" }));
    await userEvent.click(screen.getByRole("tab", { name: /Warehouses/ }));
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
    await userEvent.click(await screen.findByRole("button", { name: "See everything" }));
    await userEvent.click(screen.getByRole("tab", { name: /Warehouses/ }));
    await userEvent.type(screen.getByRole("textbox", { name: "Address for Main warehouse" }), "Veldstraat 1");
    await userEvent.tab();
    const city = screen.getByRole("textbox", { name: "City for Main warehouse" });
    expect(city).toHaveFocus();
    await userEvent.type(city, "Gent");
    await userEvent.tab();
    await waitFor(() => expect(calls).toHaveLength(2));
    expect(JSON.parse(calls[1].body!).warehouses[0]).toMatchObject({ line1: "Veldstraat 1", city: "Gent" });
  });

  it("shows issues with no product under needs-you, grouped, and keeps the AI's notes out of the way", async () => {
    const stockIssues = Array.from({ length: 300 }, () => ({ sheet: "Stock", message: 'warehouse "Main warehouse" is not in the Warehouses tab' }));
    const issues = [...stockIssues, { sheet: "Warehouses", message: "name, address line 1, city and postcode are required", ref: "Main warehouse" }];
    stub(base({ status: "ready_to_check", kind: "ai", ai: { about: {}, notes: ["Reused category t-shirts."], plan: { ...plan, issues } as SetupPlan } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    const needs = await screen.findByRole("region", { name: "301 things need you" });
    expect(needs).toHaveTextContent('Stock: warehouse "Main warehouse" is not in the Warehouses tab (300 lines)');
    expect(needs).toHaveTextContent("Warehouses, Main warehouse: name, address line 1, city and postcode are required");
    expect(within(needs).getAllByRole("listitem")).toHaveLength(2);
    expect(screen.queryByText("Reused category t-shirts.")).toBeNull();
    await userEvent.click(screen.getByRole("button", { name: "See everything" }));
    expect(screen.getByText("Reused category t-shirts.")).toBeInTheDocument();
  });

  it("names the warehouse in an error, not a spreadsheet row the seller never saw", async () => {
    const issues = [
      { sheet: "Warehouses", row: 2, message: "contact phone is required", ref: "Main warehouse" },
      { sheet: "Warehouses", message: "add at least one warehouse to use the Stock tab" },
    ];
    stub(base({ status: "ready_to_check", kind: "ai", ai: { about: {}, plan: { ...plan, issues } as SetupPlan } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    const summary = await screen.findByRole("region", { name: "2 things need you" });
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
    stub(base({ status: "completed", kind: "ai", ai: { about: {}, plan, report: { Failed: 0, Steps: [{ step: "products", created: 2, already_there: 0 }, { step: "stock", created: 3, already_there: 0 }, { step: "warehouses", created: 0, already_there: 0 }, { step: "seo", created: 2, already_there: 0 }] } } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    expect(await screen.findByRole("heading", { name: "Your store is set up" })).toBeInTheDocument();
    // Stock is set to the file's numbers, new or not, so it is never called added.
    expect(screen.getByText("Added 2 products and 2 search descriptions. Set 3 stock levels to the numbers in your file.")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "payments" })).toHaveAttribute("href", "/settings/payments");
  });

  it("warns about discount codes on Check and says they will be paused", async () => {
    const withCodes: SetupPlan = { ...plan, discounts: [
      { code: "FREE100", type: "percentage", applies: "all", value: "100" },
      { code: "TAKE20", type: "fixed amount", applies: "all", value: "20" },
      { code: "SUMMER10", type: "percentage", applies: "all", value: "10", ends: "2027-03-01" },
    ] };
    stub(base({ status: "ready_to_check", kind: "ai", ai: { about: {}, plan: withCodes } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    const box = await screen.findByRole("region", { name: "Discount codes" });
    expect(box).toHaveTextContent("3 discount codes found. We add them paused: none work until you turn them on in Coupons.");
    expect(within(box).getByText(/FREE100/)).toHaveTextContent("FREE100: 100% off, on everything, no end date or use limit");
    // 20 off is more than the cheapest product (10).
    expect(within(box).getByText(/TAKE20/)).toHaveTextContent("TAKE20: 20 off, as much as a product costs, on everything, no end date or use limit");
    expect(within(box).queryByText(/SUMMER10/)).toBeNull();
  });

  it("says added discount codes are paused when done", async () => {
    stub(base({ status: "completed", kind: "ai", ai: { about: {}, plan, report: { Failed: 0, Steps: [{ step: "discounts", created: 2, already_there: 0 }] } } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    expect(await screen.findByText(/Your 2 discount codes are paused/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Coupons" })).toHaveAttribute("href", "/marketing/coupons");
  });

  it("has three steps: upload, check, done", async () => {
    stub(base({ status: "ready_to_check", kind: "ai", ai: { about: {}, plan } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    const steps = within(await screen.findByRole("list", { name: "Setup progress" })).getAllByRole("listitem");
    expect(steps.map((x) => x.textContent)).toEqual(["✓ Upload (done)", "● Check", "○ Done"]);
  });

  it("with no runs left, start over warns the files cannot be read again", async () => {
    stub(base({ status: "ready_to_check", kind: "ai", ai_runs_left: 0, ai: { about: {}, plan } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    await userEvent.click(await screen.findByRole("button", { name: "Start over" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(dialog).toHaveTextContent("You have no runs left");
    expect(dialog).toHaveTextContent("these products are not added");
    expect(dialog).not.toHaveTextContent("uses another run");
    expect(within(dialog).getByRole("button", { name: "Discard these products" })).toBeInTheDocument();
  });

  it("a failed run offers retry and start over", async () => {
    stub(base({ status: "failed", kind: "ai", ai: { about: {}, error: "Our AI service is busy." } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    expect(await screen.findByRole("alert")).toHaveTextContent("Our AI service is busy.");
    expect(screen.getByRole("button", { name: "Try again" })).toBeEnabled();
    expect(screen.getByRole("button", { name: "Start over with new files" })).toBeEnabled();
  });
});

describe("Pages on the check screen", () => {
  const clean: SetupPlan = { ...plan, products: [plan.products![0]], stock: [plan.stock![0]], issues: [] };
  const pages = {
    pages: [
      { slug: "returns", title: "Returns", body: "Return within [number of days to return an item].", status: "draft" as const, exists: true, source: "ai" as const },
      { slug: "shipping", title: "Shipping", body: "Orders arrive in [delivery time for domestic orders]. Shipping costs [shipping fee].", status: "draft" as const, source: "ai" as const },
      { slug: "faq", title: "FAQ", body: "## Shipping\nWe ship fast.", status: "draft" as const, source: "ai" as const },
    ],
    store_seo: { title: "Acme", description: "Hand-made bags from Sydney." },
    product_seo: { blue: { title: "Blue shirt", description: "Soft" } },
  };
  const ready = (p = pages, over: Partial<AssistedRequest> = {}) => base({ status: "ready_to_check", kind: "ai", ai: { about: {}, plan: clean, pages: p }, ...over });
  const show = () => render(<AssistedSetupClient storeId="s1" editable currency="AUD" />);

  it("gives each page one status, and blanks as boxes with their unit; blanks do not block Create", async () => {
    stub(ready());
    show();
    expect(await screen.findByRole("heading", { name: "Your pages" })).toBeInTheDocument();
    expect(screen.getByText(/not legal advice/)).toBeInTheDocument();
    const row = (t: string) => screen.getByRole("group", { name: t });
    expect(within(row("Returns")).getByText("Keeping your existing page")).toBeInTheDocument();
    expect(within(row("Returns")).queryByRole("textbox")).toBeNull();
    expect(within(row("Shipping")).getByText("Saved as draft · 2 blanks left")).toBeInTheDocument();
    expect(within(row("FAQ")).getByText("Added")).toBeInTheDocument();
    expect(screen.getByRole("textbox", { name: "Delivery time for domestic orders" })).toHaveAccessibleDescription(/business days/);
    expect(screen.getByRole("textbox", { name: "Shipping fee" })).toHaveAccessibleDescription(/A\$/);
    expect(screen.getByRole("checkbox", { name: "Free shipping" })).not.toBeChecked();
    expect(screen.getByRole("button", { name: "Create my store" })).toBeEnabled();
  });

  it("a suggestion fills the box and is marked; Save writes the units into the page", async () => {
    const calls = stub(ready());
    show();
    await userEvent.click(await screen.findByRole("button", { name: "Use 3-5 business days" }));
    expect(screen.getByRole("textbox", { name: "Delivery time for domestic orders" })).toHaveValue("3-5");
    expect(screen.getByText("Suggested. Check it fits your shop.")).toBeInTheDocument();
    await userEvent.type(screen.getByRole("textbox", { name: "Shipping fee" }), "10");
    await userEvent.click(screen.getByRole("button", { name: "Save Shipping" }));
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(JSON.parse(calls[0].body!).pages[0]).toMatchObject({ slug: "shipping", status: "approved", body: "Orders arrive in 3-5 business days. Shipping costs A$10.00." });
  });

  it("Free shipping writes free, with no amount invented", async () => {
    const calls = stub(ready());
    show();
    await userEvent.click(await screen.findByRole("checkbox", { name: "Free shipping" }));
    expect(screen.getByRole("textbox", { name: "Shipping fee" })).toBeDisabled();
    expect(screen.queryByRole("button", { name: /Use A\$/ })).toBeNull();
    await userEvent.click(screen.getByRole("button", { name: "Save Shipping" }));
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(JSON.parse(calls[0].body!).pages[0].body).toContain("Shipping costs free.");
  });

  it("Replace on an existing page saves it, then shows its blanks", async () => {
    const replaced = { ...pages, pages: [{ ...pages.pages[0], replace: true }, ...pages.pages.slice(1)] };
    const calls = stub(ready(), ready(replaced));
    show();
    await userEvent.click(await screen.findByRole("checkbox", { name: "Replace my current returns page" }));
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(JSON.parse(calls[0].body!).pages[0]).toMatchObject({ slug: "returns", replace: true, status: "draft" });
    expect(await screen.findByRole("textbox", { name: "Number of days to return an item" })).toHaveAccessibleDescription(/days/);
  });

  it("unticking a page leaves it out", async () => {
    const calls = stub(ready());
    show();
    await userEvent.click(await screen.findByRole("checkbox", { name: "Add FAQ" }));
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(JSON.parse(calls[0].body!).pages[0]).toMatchObject({ slug: "faq", status: "skipped" });
  });

  it("Create approves only finished drafts; pages with blanks go in as drafts", async () => {
    const calls = stub(ready());
    show();
    await userEvent.click(await screen.findByRole("button", { name: "Create my store" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(dialog).toHaveTextContent("1 page with blanks is saved as a draft");
    await userEvent.click(within(dialog).getByRole("button", { name: "Create my store" }));
    await waitFor(() => expect(calls).toHaveLength(2));
    expect(JSON.parse(calls[0].body!).pages).toEqual([expect.objectContaining({ slug: "faq", status: "approved" })]);
    expect(calls[1]).toMatchObject({ method: "POST", url: "/api/admin/stores/s1/assisted-onboarding/ai/create" });
  });

  it("a later run lists only pages the store does not have", async () => {
    const later = { ...pages, pages: [pages.pages[0], { ...pages.pages[2], exists: true }] };
    stub(ready(later, { ai_consented_at: "2026-12-30T04:00:00Z" }));
    show();
    expect(await screen.findByText(/Your pages are kept as they are/)).toBeInTheDocument();
    expect(screen.queryByRole("group", { name: "Returns" })).toBeNull();
  });

  it("Edit still saves the page", async () => {
    const calls = stub(ready());
    show();
    await userEvent.click(await screen.findByRole("button", { name: "Edit FAQ" }));
    const body = screen.getByRole("textbox", { name: "Text of FAQ" });
    await userEvent.clear(body);
    await userEvent.type(body, "Ask us anything.");
    await userEvent.click(screen.getByRole("button", { name: "Save FAQ" }));
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(JSON.parse(calls[0].body!).pages[0]).toMatchObject({ slug: "faq", status: "approved", body: "Ask us anything." });
  });

  it("a rerun that only sets stock says so, without claiming nothing happened", async () => {
    const report = { Failed: 0, Steps: [{ step: "products", created: 0, already_there: 100 }, { step: "stock", created: 300, already_there: 0 }] };
    stub(base({ status: "completed", kind: "ai", ai: { about: {}, plan, report } }));
    show();
    expect(await screen.findByText("Nothing new to add. Set 300 stock levels to the numbers in your file.")).toBeInTheDocument();
    expect(screen.getByText("Already in your store and kept as it was: 100 products.")).toBeInTheDocument();
  });

  it("says what a kept product did not get from the file", async () => {
    const skipped = "Black Tee: already in your store and kept as it was, so TEE-M and their stock were not added; add them in Products";
    const report = { Failed: 0, Steps: [{ step: "products", created: 2, already_there: 1, skipped: [skipped] }, { step: "stock", created: 5, already_there: 0 }] };
    stub(base({ status: "completed", kind: "ai", ai: { about: {}, plan, report } }));
    show();
    expect(await screen.findByText("Not added from your files:")).toBeInTheDocument();
    expect(screen.getByText(skipped)).toBeInTheDocument();
  });
});

describe("After a run", () => {
  const report = { Failed: 0, Steps: [{ step: "products", created: 2, already_there: 0 }] };
  const done = (over: Partial<AssistedRequest> = {}) =>
    base({ status: "completed", kind: "ai", ai_runs_left: 2, ai: { about: {}, plan, report, photos: { blue: ["images/blue.jpg"] } }, ...over });

  it("offers the next steps: photos for free, more products for a run, and pages", async () => {
    stub(done());
    render(<AssistedSetupClient storeId="s1" editable currency="AUD" />);
    expect(await screen.findByRole("heading", { name: "What next?" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Add photos" })).toHaveAttribute("href", "/products/photos");
    expect(screen.getByRole("button", { name: "Add from a spreadsheet" })).toBeEnabled();
    expect(screen.getByText("2 runs left")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Go to Settings › Pages" })).toHaveAttribute("href", "/settings/pages");
    expect(screen.getByText(/Red shirt has no photo/)).toBeInTheDocument();
  });

  it("with no runs left, points to adding by hand or our team", async () => {
    stub(done({ ai_runs_left: 0 }));
    render(<AssistedSetupClient storeId="s1" editable currency="AUD" />);
    expect(await screen.findByRole("link", { name: "Add a product" })).toHaveAttribute("href", "/products/new");
    expect(screen.queryByRole("button", { name: "Add from a spreadsheet" })).toBeNull();
  });

  it("a later run's upload screen does not ask for consent or shop details again", async () => {
    stub(done({ ai_consented_at: "2026-12-30T04:00:00Z" }));
    render(<AssistedSetupClient storeId="s1" editable currency="AUD" />);
    await userEvent.click(await screen.findByRole("button", { name: "Add from a spreadsheet" }));
    expect(await screen.findByText(/You agreed on 30 Dec 2026/)).toBeInTheDocument();
    expect(screen.queryByRole("checkbox", { name: /allowed to share/ })).toBeNull();
    expect(screen.queryByText(/Tell us about your shop/)).toBeNull();
    expect(screen.getByText(/We only add what is new/)).toBeInTheDocument();
  });

  it("photos dropped on a later run go to Add photos instead of starting a run", async () => {
    const calls = stub(done({ ai_consented_at: "2026-12-30T04:00:00Z" }));
    const { container } = render(<AssistedSetupClient storeId="s1" editable currency="AUD" />);
    await userEvent.click(await screen.findByRole("button", { name: "Add from a spreadsheet" }));
    await userEvent.upload(container.querySelector('input[type="file"]') as HTMLInputElement, new File(["x"], "red-shirt.jpg", { type: "image/jpeg" }));
    expect(await screen.findByText(/No spreadsheet here/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Add photos to your products" })).toHaveAttribute("href", "/products/photos");
    expect(calls).toHaveLength(0);
  });
});

describe("skipProduct", () => {
  it("drops the product and only its stock", () => {
    const out = skipProduct(plan, "blue");
    expect(out.products!.map((p) => p.code)).toEqual(["red"]);
    expect(out.stock).toEqual([{ sku: "R-1", warehouse: "Main", qty: 1 }]);
  });
});
