import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative, sep } from "node:path";

import { describe, expect, it } from "vitest";

import { PAGE_ACCESS, accessFor, canEdit, canView } from "./page-access";

describe("canView / canEdit", () => {
  it("ranks owner > admin > staff > viewer", () => {
    expect(canView("owner", "/settings/shipping")).toBe(true);
    expect(canView("admin", "/settings/shipping")).toBe(true);
    expect(canView("staff", "/settings/shipping")).toBe(false);
    expect(canView("viewer", "/settings/shipping")).toBe(false);
    expect(canEdit("admin", "/settings/domains")).toBe(false);
    expect(canEdit("owner", "/settings/domains")).toBe(true);
  });

  // Staff-gated reads (RequireTenantRelation(RoleStaff)) exclude a viewer.
  it("keeps a viewer out of staff-gated pages", () => {
    expect(canView("staff", "/orders")).toBe(true);
    expect(canView("viewer", "/orders")).toBe(false);
    expect(canView("viewer", "/settings/stores")).toBe(true);
    expect(canEdit("viewer", "/settings/stores")).toBe(false);
  });

  it("lets a cashier reach only the sale screen", () => {
    expect(canView("cashier", "/sell")).toBe(true);
    for (const path of ["/dashboard", "/orders", "/settings/stores", "/support/help"]) {
      expect(canView("cashier", path)).toBe(false);
    }
  });

  it("matches dynamic segments and the longest pattern", () => {
    expect(accessFor("/orders/0b6c")?.title).toBe("Orders");
    expect(accessFor("/marketing/segments/abc/edit")?.view).toBe("admin");
    expect(accessFor("/marketing/segments")?.view).toBe("staff");
    expect(accessFor("/products/new")?.view).toBe("admin");
    expect(accessFor("/products/123")?.view).toBe("staff");
    expect(accessFor("/settings/billing/plan-change?x=1")?.title).toBe("Billing");
  });

  it("denies a path it does not know", () => {
    expect(accessFor("/nowhere")).toBeUndefined();
    expect(canView("owner", "/nowhere")).toBe(false);
  });

  it("denies when the role is missing", () => {
    expect(canView(undefined, "/settings/stores")).toBe(false);
  });
});

// Pinned on purpose: changing a row should be a decision made against the API,
// not a side effect. Sources at commit 012a0a60 of
// services/marketplace-api/internal/handlers/admin/routes.go — products L251-257,
// orders L359-449, returns L463-486, supported-providers L511, payments L518-529,
// shipping L535-543, delivery L547, warehouses L564-583, tax L589-594, coupons
// L602-616, gift cards L624-638, loyalty L646-666, campaigns L690-716, customers
// L724-741, reviews L749-766, segments L774-788, domains L796-819, subscription
// L827-895, in-store L920-939, audit logs L967-972, dashboard L978-996, tickets
// L1003-1017, notifications L1025-1044, branding L1051-1059, pages L1072-1086,
// webhooks L1094-1114; SSO L183-194, account L210-236; role constants in
// internal/authz/*_roles.go. If the API moves a role, update PAGE_ACCESS and
// this pin together.
describe("PAGE_ACCESS pin", () => {
  it("matches the API's role gates", () => {
    const flat = Object.fromEntries(
      Object.entries(PAGE_ACCESS).map(([k, v]) => [k, `${v.view}/${v.edit ?? "-"}`]),
    );
    expect(flat).toEqual({
      "/dashboard": "staff/-",
      "/products": "staff/admin",
      "/products/new": "admin/admin",
      "/products/[id]": "staff/admin",
      "/products/categories": "staff/admin",
      "/products/import": "admin/admin",
      "/orders": "staff/admin",
      "/orders/returns": "staff/admin",
      "/sell": "sell/sell",
      "/customers": "staff/admin",
      "/customers/reviews": "staff/admin",
      "/marketing/campaigns": "staff/admin",
      "/marketing/campaigns/new": "admin/admin",
      "/marketing/segments": "staff/admin",
      "/marketing/segments/new": "admin/admin",
      "/marketing/segments/[id]/edit": "admin/admin",
      "/marketing/coupons": "staff/admin",
      "/marketing/coupons/new": "admin/admin",
      "/marketing/gift-cards": "staff/admin",
      "/marketing/gift-cards/new": "admin/admin",
      "/marketing/loyalty": "staff/admin",
      "/settings/stores": "viewer/admin",
      "/settings/themes": "staff/admin",
      "/settings/pages": "staff/admin",
      "/settings/domains": "admin/owner",
      "/settings/payments": "admin/owner",
      "/settings/shipping": "admin/admin",
      "/settings/in-store": "admin/admin",
      "/settings/team": "viewer/admin",
      "/settings/sso": "admin/owner",
      "/settings/audit-logs": "staff/-",
      "/settings/account": "staff/admin",
      "/settings/testimonial": "admin/owner",
      "/settings/security": "viewer/viewer",
      "/settings/notifications": "staff/staff",
      "/settings/billing": "admin/owner",
      "/settings/attestation": "owner/owner",
      "/settings/tax-id": "owner/owner",
      "/settings/webhooks": "staff/admin",
      "/stores/close-before-downgrade": "admin/owner",
      "/support/tickets": "staff/staff",
      "/support/help": "viewer/-",
      "/support/platform": "viewer/viewer",
    });
  });
});

// Drift guard, admin side: every page under app/(admin) must be guarded with
// its own route (or sit under a guarded layout), or be a bare redirect. A new
// page without an entry fails here rather than shipping an error to staff.
describe("every admin page is guarded", () => {
  const root = join(__dirname, "../../app/(admin)");
  const files: string[] = [];
  const walk = (dir: string) => {
    for (const name of readdirSync(dir)) {
      const p = join(dir, name);
      if (statSync(p).isDirectory()) walk(p);
      else if (name === "page.tsx") files.push(p);
    }
  };
  walk(root);

  const routeOf = (file: string) =>
    "/" + relative(root, file).split(sep).slice(0, -1).join("/");
  const guardIn = (file: string) => readFileSync(file, "utf8").match(/noAccess\("([^"]+)"\)/)?.[1];

  it.each(files.map((f) => [routeOf(f), f]))("%s", (route, file) => {
    const src = readFileSync(file, "utf8");
    if (/\bredirect\(/.test(src) && !/\bawait\b/.test(src)) return; // bare redirect
    // The page, or the nearest layout between it and (admin), names the route.
    let dir = join(file, "..");
    let guarded: string | undefined = guardIn(file);
    while (!guarded && dir !== root) {
      try {
        guarded = guardIn(join(dir, "layout.tsx"));
      } catch {
        // no layout here
      }
      dir = join(dir, "..");
    }
    expect(guarded, `${route} calls noAccess(...)`).toBeDefined();
    expect(route === guarded || route.startsWith(guarded + "/"), `${route} guarded as ${guarded}`).toBe(true);
    expect(accessFor(route), `${route} has a PAGE_ACCESS entry`).toBeDefined();
  });

  it("has no table entry without a page", () => {
    const routes = files.map(routeOf);
    for (const key of Object.keys(PAGE_ACCESS)) {
      expect(routes, key).toContain(key);
    }
  });
});
