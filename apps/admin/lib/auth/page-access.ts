// Which role can open, and which can change, each admin page. UX only: the
// API is the real gate and answers a denied read with 404, which pages used
// to show as "Unable to load…". This keeps those pages out of the menu and
// shows a plain "no access" state instead.
//
// Each row is the API's own minimum for the endpoints the page cannot render
// without (view) and for its writes (edit). Sources, all in
// services/marketplace-api:
//   R = internal/handlers/admin/routes.go (RequireTenantRelation per route)
//   A = internal/authz/*_roles.go (the *ViewRole / *EditRole constants)
//   P = internal/platform (team, stores, testimonial; FGA relations in
//       internal/authz/pg/roles.go)
// When a route's role changes there, change the row here; page-access.test.ts
// pins the table so the change is deliberate.
//
// Roles rank as authz.rolePriority does: owner > admin > staff > viewer.
// "sell" is can_sell_in_store: cashier, or staff and above. A cashier is
// outside the ranking and reaches only "sell" pages. Store-scoped roles
// (manager/staff/viewer on a store) never reach here: the admin session
// carries the tenant role only, and RequireTenantRelation checks the tenant.

import type { TenantRole } from "@/lib/api/platform-api";

export type Need = "owner" | "admin" | "staff" | "viewer" | "sell";

export interface PageAccess {
  /** Page name for the "no access" message. */
  title: string;
  view: Need;
  /** Absent: the page has nothing to change. */
  edit?: Need;
}

// Keys are route patterns; a [segment] matches any value, and the longest
// matching key wins, so "/orders" covers "/orders/[id]" unless listed.
export const PAGE_ACCESS: Record<string, PageAccess> = {
  // R GET /dashboard, /dashboard/metrics/*, /dashboard/setup-progress: staff
  "/dashboard": { title: "Dashboard", view: "staff" },

  // R products GET staff; POST/PATCH admin, DELETE owner
  "/products": { title: "Products", view: "staff", edit: "admin" },
  "/products/new": { title: "New product", view: "admin", edit: "admin" },
  "/products/[id]": { title: "Products", view: "staff", edit: "admin" },
  // R categories GET staff; writes admin
  "/products/categories": { title: "Categories", view: "staff", edit: "admin" },
  // A CSVImportRole admin (history is CSVImportViewRole staff, but the page is the upload)
  "/products/import": { title: "Import products", view: "admin", edit: "admin" },

  // A OrdersViewRole staff, OrdersEditRole admin
  "/orders": { title: "Orders", view: "staff", edit: "admin" },
  // A ReturnsViewRole staff, ReturnsEditRole admin
  "/orders/returns": { title: "Returns & replacements", view: "staff", edit: "admin" },
  // A InStoreSellRole = can_sell_in_store
  "/sell": { title: "In-store sale", view: "sell", edit: "sell" },

  // A CustomersViewRole staff, CustomersEditRole admin
  "/customers": { title: "Customers", view: "staff", edit: "admin" },
  // A ReviewsViewRole staff, ReviewsEditRole admin
  "/customers/reviews": { title: "Reviews", view: "staff", edit: "admin" },

  // A CampaignsViewRole staff, CampaignsEditRole admin (segments share them)
  "/marketing/campaigns": { title: "Campaigns", view: "staff", edit: "admin" },
  "/marketing/campaigns/new": { title: "New campaign", view: "admin", edit: "admin" },
  "/marketing/segments": { title: "Segments", view: "staff", edit: "admin" },
  "/marketing/segments/new": { title: "New segment", view: "admin", edit: "admin" },
  "/marketing/segments/[id]/edit": { title: "Edit segment", view: "admin", edit: "admin" },
  // R coupons GET staff; writes admin
  "/marketing/coupons": { title: "Coupons", view: "staff", edit: "admin" },
  "/marketing/coupons/new": { title: "New coupon", view: "admin", edit: "admin" },
  // A GiftCardsViewRole staff, GiftCardsEditRole admin
  "/marketing/gift-cards": { title: "Gift cards", view: "staff", edit: "admin" },
  "/marketing/gift-cards/new": { title: "Issue gift card", view: "admin", edit: "admin" },
  // A LoyaltyViewRole staff, LoyaltyEditRole admin
  "/marketing/loyalty": { title: "Loyalty", view: "staff", edit: "admin" },

  // P stores list + locations are member reads; writes can_manage_stores /
  // can_edit_settings (owner, admin)
  "/settings/stores": { title: "Stores", view: "viewer", edit: "admin" },
  // A BrandingViewRole staff, BrandingEditRole admin
  "/settings/themes": { title: "Branding", view: "staff", edit: "admin" },
  // A PageViewRole staff, PageEditRole admin
  "/settings/pages": { title: "Pages", view: "staff", edit: "admin" },
  // A DomainsViewRole admin, DomainsEditRole owner
  "/settings/domains": { title: "Domains", view: "admin", edit: "owner" },
  // R supported-providers, payments GET, settings/tax GET: admin; PUT owner
  "/settings/payments": { title: "Payments", view: "admin", edit: "owner" },
  // R supported-providers, settings/shipping GET, warehouses GET,
  // settings/delivery: admin. Carrier and warehouse writes are owner;
  // delivery writes are admin, so admin can change part of the page.
  "/settings/shipping": { title: "Shipping", view: "admin", edit: "admin" },
  // R GET/PUT /in-store/settings: admin
  "/settings/in-store": { title: "In-store sales", view: "admin", edit: "admin" },
  // P GET /internal/tenants/:id/members has no role check (any member);
  // invites and role changes need can_invite_members (owner, admin)
  "/settings/team": { title: "Team", view: "viewer", edit: "admin" },
  // R sso read admin, sso write owner (plus the Pro plan gate)
  "/settings/sso": { title: "Single sign-on", view: "admin", edit: "owner" },
  // A AuditLogsViewRole staff
  "/settings/audit-logs": { title: "Audit logs", view: "staff" },
  // A AccountViewRole staff, AccountEditRole admin
  "/settings/account": { title: "Account", view: "staff", edit: "admin" },
  // P testimonial: can_edit_store_settings (tenant admin+) to read; the
  // handler lets only the owner write
  "/settings/testimonial": { title: "Your testimonial", view: "admin", edit: "owner" },
  // auth-bff: the signed-in user's own sign-in methods
  "/settings/security": { title: "Security", view: "viewer", edit: "viewer" },
  // A NotificationsViewRole staff, NotificationsEditRole staff
  "/settings/notifications": { title: "Notifications", view: "staff", edit: "staff" },
  // A SubscriptionViewRole admin, SubscriptionEditRole owner
  "/settings/billing": { title: "Billing", view: "admin", edit: "owner" },
  // R tax routes are SubscriptionEditRole (owner); the pages are only the form
  "/settings/attestation": { title: "Tax attestation", view: "owner", edit: "owner" },
  "/settings/tax-id": { title: "Tax ID", view: "owner", edit: "owner" },
  // R webhooks GET staff; writes admin
  "/settings/webhooks": { title: "Webhooks", view: "staff", edit: "admin" },
  // subscription downgrade flow: SubscriptionViewRole admin, edit owner
  "/stores/close-before-downgrade": { title: "Close stores", view: "admin", edit: "owner" },

  // A TicketsViewRole staff, TicketsEditRole staff
  "/support/tickets": { title: "Support tickets", view: "staff", edit: "staff" },
  // Static help articles
  "/support/help": { title: "Help Center", view: "viewer" },
  // tesserix platform tickets: service-to-service, tenant-scoped, no role check
  "/support/platform": { title: "Platform support", view: "viewer", edit: "viewer" },
};

const RANK: Record<TenantRole, number> = { owner: 4, admin: 3, staff: 2, viewer: 1, cashier: 0 };

function meets(role: TenantRole | undefined, need: Need): boolean {
  if (!role) return false;
  if (need === "sell") return role === "cashier" || RANK[role] >= RANK.staff;
  return RANK[role] >= RANK[need];
}

function segments(path: string): string[] {
  return (path.split(/[?#]/)[0] ?? "").split("/").filter(Boolean);
}

export function accessFor(path: string): PageAccess | undefined {
  const parts = segments(path);
  let best: { len: number; access: PageAccess } | undefined;
  for (const [key, access] of Object.entries(PAGE_ACCESS)) {
    const k = segments(key);
    if (k.length > parts.length || (best && k.length <= best.len)) continue;
    if (k.every((s, i) => s === parts[i] || s.startsWith("["))) best = { len: k.length, access };
  }
  return best?.access;
}

/** Unknown paths are denied: every admin page has a row (see the test). */
export function canView(role: TenantRole | undefined, path: string): boolean {
  const a = accessFor(path);
  return !!a && meets(role, a.view);
}

export function canEdit(role: TenantRole | undefined, path: string): boolean {
  const a = accessFor(path);
  return !!a?.edit && meets(role, a.edit);
}
