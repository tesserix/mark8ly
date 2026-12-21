import { BarChart3, Package, ShoppingCart, Users, Megaphone, Settings, HelpCircle } from "lucide-react";
import type { TenantRole } from "@/lib/api/platform-api";
import { publicConfig } from "@/lib/config";
import { canView } from "@/lib/auth/page-access";

export interface NavLeaf {
  label: string;
  href: string;
  /**
   * Optional group label for sections with many items. Consecutive leaves
   * sharing a group render under a single eyebrow header — used by Settings
   * to break 10+ items into 4 logical clusters (STORE / SELLING / TEAM & ACCESS
   * / ACCOUNT). Leaves without a group render ungrouped.
   */
  group?: string;
}

export interface NavSection {
  key: string;
  label: string;
  icon: typeof BarChart3;
  href?: string;
  children?: NavLeaf[];
}

export const navigation: NavSection[] = [
  {
    key: "dashboard",
    label: "Dashboard",
    icon: BarChart3,
    href: "/dashboard",
  },
  {
    key: "catalog",
    label: "Products",
    icon: Package,
    href: "/products",
  },
  {
    key: "orders",
    label: "Orders",
    icon: ShoppingCart,
    children: [
      { label: "All Orders", href: "/orders" },
      { label: "Returns & replacements", href: "/orders/returns" },
      { label: "In-store sale", href: "/sell" },
    ],
  },
  {
    key: "customers",
    label: "Customers",
    icon: Users,
    children: [
      { label: "All Customers", href: "/customers" },
      { label: "Reviews", href: "/customers/reviews" },
    ],
  },
  {
    key: "marketing",
    label: "Marketing",
    icon: Megaphone,
    children: [
      { label: "Campaigns", href: "/marketing/campaigns" },
      { label: "Segments", href: "/marketing/segments" },
      { label: "Coupons", href: "/marketing/coupons" },
      { label: "Gift Cards", href: "/marketing/gift-cards" },
      { label: "Loyalty", href: "/marketing/loyalty" },
    ],
  },
  {
    key: "settings",
    label: "Settings",
    icon: Settings,
    children: [
      { group: "Store", label: "Stores", href: "/settings/stores" },
      // Pages have moved into the Branding → Pages tab.
      { group: "Store", label: "Branding", href: "/settings/themes" },
      { group: "Store", label: "Domains", href: "/settings/domains" },
      { group: "Selling", label: "Payments", href: "/settings/payments" },
      { group: "Selling", label: "Shipping", href: "/settings/shipping" },
      { group: "Selling", label: "In-store sales", href: "/settings/in-store" },
      { group: "Team & access", label: "Team", href: "/settings/team" },
      { group: "Team & access", label: "Single sign-on", href: "/settings/sso" },
      { group: "Team & access", label: "Audit Logs", href: "/settings/audit-logs" },
      { group: "Account", label: "Account", href: "/settings/account" },
      { group: "Account", label: "Your testimonial", href: "/settings/testimonial" },
      { group: "Account", label: "Security", href: "/settings/security" },
      { group: "Account", label: "Notifications", href: "/settings/notifications" },
      { group: "Account", label: "Billing", href: "/settings/billing" },
    ],
  },
  {
    key: "support",
    label: "Support",
    icon: HelpCircle,
    children: [
      { label: "Tickets", href: "/support/tickets" },
      ...(publicConfig.supportChatEnabled ? [{ label: "Live chat", href: "/support/chat" }] : []),
      { label: "Assisted setup", href: "/support/assisted-setup" },
      { label: "Help Center", href: "/support/help" },
      ...(publicConfig.platformSupportEnabled
        ? [{ label: "Platform support", href: "/support/platform" }]
        : []),
    ],
  },
];

// A cashier sells in store and nothing else (#1104); the middleware keeps
// them on /sell, so the rest of the navigation would only lead back there.
const cashierNavigation: NavSection[] = [
  { key: "sell", label: "In-store sale", icon: ShoppingCart, href: "/sell" },
];

// inStoreEnabled: the store sells in store (Settings → In-store sales); when
// off, the sale screen leaves the menu but its setting stays.
// Everyone else sees only the pages their role can read (lib/auth/page-access).
export function navigationFor(role: TenantRole | undefined, inStoreEnabled: boolean): NavSection[] {
  if (role === "cashier") return cashierNavigation;
  const shown = (href: string) => canView(role, href) && (inStoreEnabled || href !== "/sell");
  return navigation.flatMap((s) => {
    if (!s.children) return s.href && shown(s.href) ? [s] : [];
    const children = s.children.filter((c) => shown(c.href));
    return children.length ? [{ ...s, children }] : [];
  });
}
