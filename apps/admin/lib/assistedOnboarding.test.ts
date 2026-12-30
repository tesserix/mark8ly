import { describe, expect, it } from "vitest";

import type { AssistedRequest } from "./assistedOnboarding";

import { blanks, fillBlanks, shownRequest, isAllowedProxyCall, planAIFiles, planDataFiles, planImageFiles, planPhotoFolder, blankField, blankValue, matchPhoto } from "./assistedOnboarding";

const file = (name: string, size = 10, rel?: string) => {
  const f = new File([new Uint8Array(size)], name);
  if (rel) Object.defineProperty(f, "webkitRelativePath", { value: rel });
  return f;
};

describe("planDataFiles", () => {
  it("accepts csv and xlsx under data/", () => {
    const r = planDataFiles([file("products.csv"), file("all.xlsx")]);
    expect(r.ok.map((p) => p.path)).toEqual(["data/products.csv", "data/all.xlsx"]);
  });
  it("rejects other types, empty and oversized files", () => {
    const r = planDataFiles([file("run.exe"), file("e.csv", 0), file("big.csv", 11 * 1024 * 1024)]);
    expect(r.ok).toHaveLength(0);
    expect(r.rejected).toHaveLength(3);
  });
});

describe("planImageFiles", () => {
  it("re-roots the picked folder to images/", () => {
    const r = planImageFiles([file("1.jpg", 10, "my pics/products/blue-shirt/1.jpg")]);
    expect(r.ok[0].path).toBe("images/products/blue-shirt/1.jpg");
  });
  it("rejects unknown sections, svg and bad names, and skips dotfiles", () => {
    const r = planImageFiles([
      file("a.jpg", 10, "x/random/a.jpg"),
      file("l.svg", 10, "x/brand/l.svg"),
      file("a b.jpg", 10, "x/brand/a b.jpg"),
      file(".DS_Store", 10, "x/brand/.DS_Store"),
    ]);
    expect(r.ok).toHaveLength(0);
    expect(r.rejected).toHaveLength(3);
  });
});

describe("isAllowedProxyCall", () => {
  const id = "0b6f0c1e-7c2a-4f55-9d0e-1a2b3c4d5e6f";
  it("allows the owner's review calls", () => {
    expect(isAllowedProxyCall("POST", ["approve"])).toBe(true);
    expect(isAllowedProxyCall("POST", ["request-changes"])).toBe(true);
    expect(isAllowedProxyCall("GET", ["approve"])).toBe(false);
  });
  it("allows only the five known calls", () => {
    expect(isAllowedProxyCall("GET", undefined)).toBe(true);
    expect(isAllowedProxyCall("POST", ["uploads"])).toBe(true);
    expect(isAllowedProxyCall("POST", ["uploads", id, "complete"])).toBe(true);
    expect(isAllowedProxyCall("DELETE", ["files", id])).toBe(true);
    expect(isAllowedProxyCall("POST", ["submit"])).toBe(true);
  });
  it("refuses everything else", () => {
    expect(isAllowedProxyCall("DELETE", undefined)).toBe(false);
    expect(isAllowedProxyCall("GET", ["uploads"])).toBe(false);
    expect(isAllowedProxyCall("POST", ["files", id])).toBe(false);
    expect(isAllowedProxyCall("POST", ["uploads", "../x", "complete"])).toBe(false);
    expect(isAllowedProxyCall("GET", ["..", "billing"])).toBe(false);
  });
});

import { showDashboardAssistedCard } from "./assistedOnboarding";

describe("showDashboardAssistedCard", () => {
  const now = new Date("2026-12-20T00:00:00Z");
  const days = (n: number) => new Date(now.getTime() - n * 86_400_000).toISOString();

  it("shows while the store has no products, however old", () => {
    expect(showDashboardAssistedCard({ hasProduct: false, createdAt: days(90), now })).toBe(true);
  });
  it("shows within the first 30 days", () => {
    expect(showDashboardAssistedCard({ hasProduct: true, createdAt: days(29), now })).toBe(true);
  });
  it("hides for an older store that has products", () => {
    expect(showDashboardAssistedCard({ hasProduct: true, createdAt: days(31), now })).toBe(false);
  });
});

describe("AI setup file rules", () => {
  it("takes a seller's own export and photo names", () => {
    expect(planDataFiles([file("Shopify export (1).csv")], { loose: true }).ok[0].path).toBe("data/Shopify export (1).csv");
    expect(planDataFiles([file("Shopify export (1).csv")]).ok).toHaveLength(0);
    const r = planPhotoFolder([
      file("Front (2).jpg", 10, "My Photos/Blue Linen Shirt/Front (2).jpg"),
      file("red.png", 10, "My Photos/red.png"),
      file(".DS_Store", 10, "My Photos/.DS_Store"),
      file("x.svg", 10, "My Photos/x.svg"),
      file(" a.jpg", 10, "My Photos/ a.jpg"),
    ]);
    expect(r.ok.map((p) => p.path)).toEqual(["images/Blue Linen Shirt/Front (2).jpg", "images/red.png"]);
    expect(r.rejected).toHaveLength(2);
  });
  it("proxies only the AI routes it knows", () => {
    expect(isAllowedProxyCall("POST", ["ai", "start"])).toBe(true);
    expect(isAllowedProxyCall("PUT", ["ai", "plan"])).toBe(true);
    expect(isAllowedProxyCall("POST", ["ai", "plan"])).toBe(false);
    expect(isAllowedProxyCall("PUT", ["ai", "start"])).toBe(false);
    expect(isAllowedProxyCall("POST", ["ai", "start", "x"])).toBe(false);
  });
});

describe("planAIFiles", () => {
  it("sends spreadsheets to data/ and photos to images/, from loose files or a folder", () => {
    const r = planAIFiles([
      file("catalogue.xlsx"),
      file("black-tee-1.jpg"),
      file("prices.csv", 10, "Shop/prices.csv"),
      file("1.jpg", 10, "Shop/black-tee/1.jpg"),
      file("notes.pdf"),
      file("logo.svg"),
    ]);
    expect(r.ok.map((p) => p.path)).toEqual(["data/catalogue.xlsx", "data/prices.csv", "docs/notes.pdf", "images/black-tee-1.jpg", "images/black-tee/1.jpg"]);
    expect(r.rejected.map((x) => x.name)).toEqual(["logo.svg"]);
  });
});

describe("blanks", () => {
  const body = "Email [email address] or [email address]. Paid by [customer or store]. See [our terms](/pages/terms). - [x] done";
  it("lists each placeholder once, skipping links and checkboxes", () => {
    expect(blanks(body)).toEqual(["[email address]", "[customer or store]"]);
  });
  it("fills every copy of a placeholder and leaves the rest", () => {
    expect(fillBlanks(body, { "[email address]": "hi@shop.be", "[customer or store]": " " })).toBe(
      "Email hi@shop.be or hi@shop.be. Paid by [customer or store]. See [our terms](/pages/terms). - [x] done",
    );
  });
});

describe("shownRequest", () => {
  const r = (id: string, status: AssistedRequest["status"]) => ({ id, status, kind: "ai" as const, note: "", files_archived: false, files_deleted: false, files: [] });
  it("hides an abandoned run, and the finished run the seller chose to add to", () => {
    expect(shownRequest(r("a", "abandoned"), undefined).status).toBe("none");
    expect(shownRequest(r("run-1", "completed"), "run-1").status).toBe("none");
  });
  it("shows the next run's result, even after Add more", () => {
    expect(shownRequest(r("run-2", "completed"), "run-1").status).toBe("completed");
    expect(shownRequest(r("run-2", "reading"), "run-1").status).toBe("reading");
  });
});

describe("planAIFiles documents", () => {
  it("sends policy documents to docs/ so the pages step can read them", () => {
    const md = new File(["# Returns"], "returns-policy.md", { type: "text/markdown" });
    const pdf = new File(["%PDF"], "Terms.pdf", { type: "application/pdf" });
    const { ok, rejected } = planAIFiles([md, pdf]);
    expect(rejected).toEqual([]);
    expect(ok.map((p) => [p.path, p.contentType])).toEqual([
      ["docs/returns-policy.md", "text/markdown"],
      ["docs/Terms.pdf", "application/pdf"],
    ]);
  });
});

describe("blankField", () => {
  it("gives a delivery time business days and a suggestion", () => {
    expect(blankField("[delivery time for domestic orders]", "AUD")).toEqual({ unit: "business days", suggest: "3-5", money: false });
  });
  it("gives a fee the store currency, a Free option and no invented amount", () => {
    expect(blankField("[shipping fee]", "AUD")).toEqual({ prefix: "A$", money: true });
  });
  it("gives a return window days and a common value", () => {
    expect(blankField("[number of days to return an item]", "AUD")).toEqual({ unit: "days", suggest: "30", money: false });
  });
  it("offers common return conditions", () => {
    expect(blankField("[conditions for change-of-mind returns]", "AUD").suggest).toMatch(/^unused/);
  });
  it("does not offer return conditions for other conditions", () => {
    expect(blankField("[conditions of using the store and purchasing products]", "AUD").suggest).toBeUndefined();
  });
  it("leaves anything else a plain box", () => {
    expect(blankField("[your shop story]", "AUD")).toEqual({ money: false });
  });
});

describe("blankValue", () => {
  it("writes the unit or currency into the page text", () => {
    expect(blankValue("3-5", { unit: "business days", money: false })).toBe("3-5 business days");
    expect(blankValue("10", { prefix: "A$", money: true })).toBe("A$10.00");
    expect(blankValue("free", { prefix: "A$", money: true })).toBe("free");
    expect(blankValue("unused, with tags", { money: false })).toBe("unused, with tags");
  });
});

describe("matchPhoto", () => {
  const products = [
    { id: "p1", title: "Linen Apron", handle: "linen-apron" },
    { id: "p2", title: "Canvas Tote", handle: "canvas-tote" },
  ];
  it("matches a photo to a product by file or folder name", () => {
    expect(matchPhoto("linen-apron.jpg", products)).toBe("p1");
    expect(matchPhoto("Linen Apron 2.JPG", products)).toBe("p1");
    expect(matchPhoto("Canvas Tote/front.png", products)).toBe("p2");
    expect(matchPhoto("canvas_tote-3.webp", products)).toBe("p2");
  });
  it("leaves a photo with no product name unmatched", () => {
    expect(matchPhoto("random-banner.png", products)).toBeUndefined();
  });
});
