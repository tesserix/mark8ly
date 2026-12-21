import { brandingTabs } from "./branding-tabs";
import { navigationFor } from "./admin-navigation";
import type { TenantRole } from "./api/platform-api";
import { canView, PAGE_ACCESS } from "./auth/page-access";

interface Destination {
  label: string;
  href: string;
  section: string;
}

const aliases: Record<string, string> = {
  "/dashboard": "overview analytics reports",
  "/products": "catalog catalogue inventory stock",
  "/products/new": "add create",
  "/products/import": "csv bulk upload",
  "/orders": "fulfilment fulfillment tracking",
  "/orders/returns": "refund exchange",
  "/sell": "pos point of sale checkout",
  "/customers": "buyers shoppers",
  "/customers/reviews": "ratings feedback",
  "/marketing/coupons": "discount promo codes",
  "/marketing/loyalty": "rewards points",
  "/settings/themes": "themes storefront",
  "/settings/themes?tab=identity": "logo favicon",
  "/settings/themes?tab=theme": "colours colors fonts typography layout",
  "/settings/themes?tab=policies": "return policy refund privacy terms",
  "/settings/themes?tab=seo": "search engine optimization metadata",
  "/settings/domains": "dns website url",
  "/settings/payments": "tax gateway checkout stripe",
  "/settings/shipping": "delivery rates",
  "/settings/in-store": "pos point of sale",
  "/settings/team": "staff members invite roles permissions",
  "/settings/sso": "sso login",
  "/settings/audit-logs": "history activity",
  "/settings/account": "profile",
  "/settings/security": "passkeys password mfa 2fa authentication",
  "/settings/notifications": "alerts email",
  "/settings/billing": "subscription invoices plans upgrade",
  "/support/tickets": "issues requests",
  "/support/tickets/new": "contact open create issue feature request suggest idea",
  "/support/chat": "live chat talk agent message",
  "/support/help": "documentation guides faq centre",
  "/support/help/videos": "tutorials",
  "/support/assisted-setup": "onboarding",
};

// Only standalone entry points. Detail, checkout and cancellation flows need context.
const nested = [
  "/products/new",
  "/products/categories",
  "/products/import",
  "/marketing/campaigns/new",
  "/marketing/segments/new",
  "/marketing/coupons/new",
  "/marketing/gift-cards/new",
  "/settings/webhooks",
  "/settings/tax-id",
  "/support/tickets/new",
  "/support/help/videos",
];

function normalize(value: string) {
  return value
    .toLowerCase()
    .normalize("NFKD")
    .replace(/\p{M}/gu, "")
    .replace(/[^\p{L}\p{N}]+/gu, " ")
    .trim();
}

export const MAX_QUERY_LENGTH = 120;

export function createNavigationSearch(role: TenantRole | undefined, inStoreEnabled: boolean) {
  const destinations: Destination[] = [];
  for (const section of navigationFor(role, inStoreEnabled)) {
    if (section.href) {
      destinations.push({ href: section.href, label: section.label, section: "" });
    }
    for (const child of section.children ?? []) {
      const context = [section.label, child.group].filter(Boolean).join(" › ");
      destinations.push({ href: child.href, label: child.label, section: context });
    }
    for (const href of nested) {
      const page = PAGE_ACCESS[href];
      if (page && href.startsWith((section.href ?? "/" + section.key) + "/") && canView(role, href)) {
        destinations.push({ href, label: page.title, section: section.label });
      }
    }
  }
  if (canView(role, "/settings/themes")) {
    for (const { key, label } of brandingTabs) {
      destinations.push({ href: "/settings/themes?tab=" + key, label, section: "Settings › Branding" });
    }
  }
  if (canView(role, "/settings/shipping")) {
    destinations.push(
      { href: "/settings/shipping#warehouses", label: "Warehouses", section: "Settings › Shipping" },
      { href: "/settings/shipping#carriers", label: "Carriers", section: "Settings › Shipping" },
    );
  }

  return indexDestinations(destinations);
}

// Posting lists retain menu order for equal scores. A word found in multiple
// fields contributes only its strongest weight, so repeated aliases never win.
function indexDestinations(destinations: Destination[]) {
  const prefixes = new Map<string, Map<Destination, number>>();
  const titles = new Map<Destination, string>();
  const sections = new Set<string>();

  for (const destination of destinations) {
    const title = normalize(destination.label);
    titles.set(destination, title);
    const section = normalize(destination.section);
    if (section) sections.add(section.split(" ")[0]!);

    function add(field: string, weight: number) {
      for (const word of field.split(" ")) {
        for (let length = 1; length <= word.length; length++) {
          const prefix = word.slice(0, length);
          let hits = prefixes.get(prefix);
          if (!hits) {
            hits = new Map();
            prefixes.set(prefix, hits);
          }
          hits.set(destination, Math.max(weight, hits.get(destination) ?? 0));
        }
      }
    }

    add(title, 5);
    add(normalize(aliases[destination.href] ?? ""), 3);
    add(section, 1);
  }

  return (query: string): Destination[] => {
    const phrase = normalize(query.slice(0, MAX_QUERY_LENGTH)).replace(/^customer support\b/, "support");
    if (!phrase) return [];
    const terms = [...new Set(phrase.split(" "))];
    const lists = terms.map((term) => prefixes.get(term));
    const first = lists[0];
    if (!first) return [];

    const matches = [];
    for (const destination of first.keys()) {
      let score = 0;
      for (const list of lists) {
        const weight = list?.get(destination);
        if (!weight) {
          score = 0;
          break;
        }
        score += weight;
      }
      if (!score) continue;
      const title = titles.get(destination);
      if (title === phrase) score += 100;
      else if (sections.has(phrase)) score = 1;
      else if (title?.startsWith(phrase)) score += 20;
      matches.push({ destination, score });
    }
    return matches.sort((a, b) => b.score - a.score).map((match) => match.destination);
  };
}
