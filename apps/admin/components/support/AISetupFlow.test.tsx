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
    stub(base({ status: "completed", kind: "ai", ai: { about: {}, plan, report: { Failed: 0, Steps: [{ step: "products", created: 2, already_there: 0 }, { step: "warehouses", created: 0, already_there: 0 }] } } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    expect(await screen.findByRole("heading", { name: "Your catalogue is ready" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "payments" })).toHaveAttribute("href", "/settings/payments");
    expect(screen.queryByText("warehouses")).toBeNull();
  });

  it("a failed run offers retry and start over", async () => {
    stub(base({ status: "failed", kind: "ai", ai: { about: {}, error: "Our AI service is busy." } }));
    render(<AssistedSetupClient storeId="s1" editable />);
    expect(await screen.findByRole("alert")).toHaveTextContent("Our AI service is busy.");
    expect(screen.getByRole("button", { name: "Try again" })).toBeEnabled();
    expect(screen.getByRole("button", { name: "Start over with new files" })).toBeEnabled();
  });
});

describe("skipProduct", () => {
  it("drops the product and only its stock", () => {
    const out = skipProduct(plan, "blue");
    expect(out.products!.map((p) => p.code)).toEqual(["red"]);
    expect(out.stock).toEqual([{ sku: "R-1", warehouse: "Main", qty: 1 }]);
  });
});
