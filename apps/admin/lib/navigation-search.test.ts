import { describe, expect, it } from "vitest";
import { createNavigationSearch } from "./navigation-search";

describe("admin navigation search", () => {
  it("finds the support section including nested tools and ranks specific matches first", () => {
    const search = createNavigationSearch("owner", true);
    expect(search("support").map((r) => r.href)).toEqual(
      expect.arrayContaining([
        "/support/tickets",
        "/support/help",
        "/support/assisted-setup",
        "/support/help/videos",
        "/support/tickets/new",
      ]),
    );
    expect(search(" SUPPORT  new tick ")[0]?.href).toBe("/support/tickets/new");
    expect(search("CSV")[0]?.href).toBe("/products/import");
    // SSO is hidden until it runs on Cognito.
    expect(search("sign on")).toEqual([]);
    expect(search("unknownxyz")).toEqual([]);
    expect(search("   ")).toEqual([]);
  });

  it("limits both direct and related matches to visible destinations", () => {
    const viewer = createNavigationSearch("viewer", true);
    expect(viewer("support").map((r) => r.href)).not.toContain("/support/tickets/new");
    expect(viewer("CSV")).toEqual([]);
    expect(viewer("payment")).toEqual([]);
    expect(createNavigationSearch("cashier", true)("support")).toEqual([]);
    expect(createNavigationSearch("staff", false)("pos")).toEqual([]);
    expect(createNavigationSearch("staff", true)("pos")[0]?.href).toBe("/sell");
  });
});

it("opens the specific branding tab and keeps it private from viewers", () => {
  const search = createNavigationSearch("staff", false);
  expect(search("return policy")[0]?.href).toBe("/settings/themes?tab=policies");
  expect(search("logo")[0]?.href).toBe("/settings/themes?tab=identity");
  expect(createNavigationSearch("viewer", false)("watermark")).toEqual([]);
});

it("keeps broad searches in menu order and ranks exact names above aliases", () => {
  const search = createNavigationSearch("owner", true);
  expect(search("support")[0]?.href).toBe("/support/tickets");
  expect(search("customer support")[0]?.href).toBe("/support/tickets");
  expect(search("billing")[0]?.href).toBe("/settings/billing");
  expect(search("pos").map((r) => r.href)).toEqual(["/sell", "/settings/in-store"]);
  expect(search("tíckets")[0]?.href).toBe("/support/tickets");
  const settings = search("settings").map((r) => r.href);
  expect(new Set(settings).size).toBe(settings.length);
});
