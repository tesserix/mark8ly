// Price + feature comparison data for the comparison landing pages, keyed
// by region so a new market is a new entry, not a new component.
//
// Every competitor figure here was read from the vendor's own page on
// CHECKED_ON; the raw notes, and the figures left out because the vendor
// page did not state them, are in docs/marketing/competitor-pricing-2026-12.md.
// A cell nobody can source is `null` and renders as "—". Do not fill one
// from a third-party summary.
//
// The mark8ly column comes from code, not copy: images per product from
// plangate/matrix.go (PlanStarter), trial from billing/trial TrialDays,
// features from the handlers that enforce them.

export type RegionId = "global" | "india" | "australia";

/** true renders a tick; a string renders as text; null is "—". */
export type CellValue = string | boolean | null;

export interface Source {
  label: string;
  url: string;
}

export interface Vendor {
  id: string;
  /** Column heading, e.g. "Shopify Basic". */
  name: string;
  /** Vendor-owned pages every figure in the column was read from. */
  sources: ReadonlyArray<Source>;
}

export interface FeatureRow {
  label: string;
  /** mark8ly first, then one value per vendor, in vendor order. */
  values: ReadonlyArray<CellValue>;
  /**
   * Per-vendor page that supports that vendor's cell, aligned with the
   * vendors (no mark8ly entry). Rows that carry it must have a URL for every
   * non-null vendor cell; the data spec enforces that.
   */
  sources?: ReadonlyArray<string | null>;
}

export interface RegionComparison {
  id: RegionId;
  caption: string;
  currencyNote: string;
  vendors: ReadonlyArray<Vendor>;
  rows: ReadonlyArray<FeatureRow>;
}

export const CHECKED_ON = "2026-12-08";
export const CHECKED_ON_LABEL = "8 December 2026";

const Y = true;
const N = null;

const SHOPIFY_GLOBAL: Vendor = {
  id: "shopify",
  name: "Shopify Basic",
  sources: [{ label: "Shopify pricing", url: "https://www.shopify.com/pricing" }],
};
const SHOPIFY_IN: Vendor = {
  id: "shopify-in",
  name: "Shopify Basic",
  sources: [{ label: "Shopify India pricing", url: "https://www.shopify.com/in/pricing" }],
};
const SHOPIFY_AU: Vendor = {
  id: "shopify-au",
  name: "Shopify Basic",
  sources: [{ label: "Shopify Australia pricing", url: "https://www.shopify.com/au/pricing" }],
};

const BC_SOURCES: ReadonlyArray<Source> = [
  { label: "Big Cartel pricing", url: "https://www.bigcartel.com/pricing" },
  {
    label: "Big Cartel plans and features",
    url: "https://www.bigcartel.com/resources/help/article/unlock-premium-features",
  },
];
const BC_PLATINUM: Vendor = { id: "bc-platinum", name: "Big Cartel Platinum", sources: BC_SOURCES };
const BC_DIAMOND: Vendor = { id: "bc-diamond", name: "Big Cartel Diamond", sources: BC_SOURCES };

const DUKAAN_SOURCES: ReadonlyArray<Source> = [
  { label: "Dukaan plans", url: "https://mydukaan.io" },
  { label: "Dukaan payments and fees", url: "https://mydukaan.io/payments" },
];
const DUKAAN_STARTER: Vendor = { id: "dukaan-starter", name: "Dukaan Starter", sources: DUKAAN_SOURCES };
const DUKAAN_GROWTH: Vendor = { id: "dukaan-growth", name: "Dukaan Growth", sources: DUKAAN_SOURCES };
const INSTAMOJO_STARTER: Vendor = {
  id: "instamojo-starter",
  name: "Instamojo Starter",
  sources: [{ label: "Instamojo pricing", url: "https://www.instamojo.com/pricing/" }],
};

const M8_EMAIL = "3,000 campaign emails a month";


/* ---------- Rows with a source per competitor cell ---------- */

type Cell = readonly [CellValue, string?];
const NONE: Cell = [null];

/** mark8ly cell, then one [value, sourceUrl] per vendor in vendor order. */
function sourcedRow(label: string, mark8ly: CellValue, ...cells: Cell[]): FeatureRow {
  return {
    label,
    values: [mark8ly, ...cells.map(([v]) => v)],
    sources: cells.map(([, url]) => url ?? null),
  };
}

const SRC = {
  shopifyThemes: "https://help.shopify.com/en/manual/online-store/themes/customizing-themes",
  shopifyCode: "https://help.shopify.com/en/manual/online-store/themes/customizing-themes/edit-code/edit-theme-code",
  shopifyReviews: "https://www.shopify.com/blog/15359677-why-online-store-owners-should-embrace-online-reviews",
  shopifyLoyalty: "https://apps.shopify.com/smile-io",
  shopifyPersonalise: "https://apps.shopify.com/categories/selling-products-custom-products-custom-file-upload/all",
  shopifyPos: "https://help.shopify.com/en/manual/sell-in-person",
  bcCustomise: "https://www.bigcartel.com/resources/help/article/how-to-customize-your-theme",
  bcCode: "https://www.bigcartel.com/resources/help/article/how-to-edit-your-theme-code",
  bcPricing: "https://www.bigcartel.com/pricing",
  dukaan: "https://mydukaan.io",
} as const;

const M8_NO_CODE = "Yes: store, branding, domain, payments, shipping and in-store sales are set up in the admin";
const M8_REVIEWS = "Built in, no app";
const M8_LOYALTY = "Built in, no app";
const M8_PERSONALISE = "Built in: up to 5 fields per product, buyer image uploads up to 15 MB";
const M8_DESIGN = "Theme settings: colours, fonts, layout, announcement bar. Custom CSS is not on this plan";
const M8_IN_STORE =
  "In-store sale screen, switched on in Settings. You record cash, card, bank transfer or other (such as UPI) taken at the counter; no card reader integration";

const SH_NO_CODE: Cell = ["Yes: theme editor", SRC.shopifyThemes];
const SH_DESIGN: Cell = ["Edit theme code (HTML, CSS, Liquid)", SRC.shopifyCode];
const SH_REVIEWS: Cell = ["Via apps", SRC.shopifyReviews];
const SH_LOYALTY: Cell = ["Via apps", SRC.shopifyLoyalty];
const SH_PERSONALISE: Cell = ["Via apps", SRC.shopifyPersonalise];
const SH_POS: Cell = ["Yes: POS features included in all plans", SRC.shopifyPos];
const BC_NO_CODE: Cell = ["Yes: shop designer settings", SRC.bcCustomise];
const BC_DESIGN: Cell = ["Edit theme HTML and CSS (paid plans)", SRC.bcCode];
const BC_REVIEWS: Cell = ["Via apps", SRC.bcPricing];
const BC_POS: Cell = [Y, SRC.bcPricing];
const DK_NO_CODE: Cell = ["Yes: no code", SRC.dukaan];
const DK_LOYALTY_GROWTH: Cell = ["Growth plan and above", SRC.dukaan];

const NO_CODE_DATA = {
  global: sourcedRow("Set up and run without code", M8_NO_CODE, SH_NO_CODE, BC_NO_CODE, BC_NO_CODE),
  india: sourcedRow("Set up and run without code", M8_NO_CODE, SH_NO_CODE, DK_NO_CODE, DK_NO_CODE, NONE),
  australia: sourcedRow("Set up and run without code", M8_NO_CODE, SH_NO_CODE, BC_NO_CODE, BC_NO_CODE),
};

export const REGIONS: Readonly<Record<RegionId, RegionComparison>> = {
  global: {
    id: "global",
    caption: "Mark8ly Studio, Shopify Basic and Big Cartel: price and features",
    currencyNote: "All prices in US dollars. Payment processing fees are excluded for every platform.",
    vendors: [SHOPIFY_GLOBAL, BC_PLATINUM, BC_DIAMOND],
    rows: [
      NO_CODE_DATA.global,
      { label: "Monthly price", values: ["US$19", "US$39", "US$15", "US$30"] },
      {
        label: "Yearly price",
        values: ["US$182 (US$15.17 a month)", "US$29 a month, billed yearly", "US$144", "US$288"],
      },
      { label: "Free trial", values: ["90 days", "3 days", "7 days", N] },
      { label: "Platform fee per sale", values: ["None", "2% with a third-party gateway", "None", "None"] },
      { label: "Products", values: ["Unlimited", "Unlimited", "50", "500"] },
      { label: "Images per product", values: ["25", N, "5", "25"] },
      { label: "Custom domain", values: [Y, Y, Y, Y] },
      { label: "Discount codes", values: [Y, Y, Y, Y] },
      { label: "Gift cards", values: [Y, Y, N, N] },
      { label: "Email marketing", values: [M8_EMAIL, Y, "Via an integration", "Via an integration"] },
      { label: "Shipping labels", values: [Y, Y, Y, Y] },
      sourcedRow("Reviews", M8_REVIEWS, SH_REVIEWS, BC_REVIEWS, BC_REVIEWS),
      sourcedRow("Loyalty points", M8_LOYALTY, SH_LOYALTY, NONE, NONE),
      sourcedRow("Personalised products (buyer text and image upload)", M8_PERSONALISE, SH_PERSONALISE, NONE, NONE),
      sourcedRow("Design changes beyond theme settings", M8_DESIGN, SH_DESIGN, BC_DESIGN, BC_DESIGN),
      sourcedRow("Sell in person", M8_IN_STORE, SH_POS, BC_POS, BC_POS),
    ],
  },
  india: {
    id: "india",
    caption: "Mark8ly Studio, Shopify Basic, Dukaan and Instamojo: price and features",
    currencyNote:
      "All prices in Indian rupees. Dukaan prices are as the vendor shows them (GST included); Instamojo adds GST. Payment gateway fees are excluded, except Instamojo, whose 5% + ₹3 fee includes its built-in gateway.",
    vendors: [SHOPIFY_IN, DUKAAN_STARTER, DUKAAN_GROWTH, INSTAMOJO_STARTER],
    rows: [
      NO_CODE_DATA.india,
      { label: "Monthly price", values: ["₹1,299", "₹1,994", "₹299", "₹999", N] },
      { label: "Yearly price", values: ["₹12,499", "₹1,499 a month, billed yearly", N, N, "₹6,999"] },
      { label: "Free trial", values: ["90 days", "3 days", N, N, "14-day money-back guarantee"] },
      {
        label: "Platform fee per sale",
        values: ["None", "2% with a third-party gateway", "3.99%, capped at ₹200", "1.99%, capped at ₹200", "5% + ₹3"],
      },
      { label: "Products", values: ["Unlimited", "Unlimited", "Unlimited", "Unlimited", "Unlimited"] },
      { label: "Images per product", values: ["25", N, N, N, "3"] },
      { label: "Custom domain", values: [Y, Y, Y, Y, Y] },
      { label: "Gift cards", values: [Y, Y, N, N, N] },
      { label: "Email marketing", values: [M8_EMAIL, Y, N, N, N] },
      sourcedRow("Reviews", M8_REVIEWS, SH_REVIEWS, NONE, NONE, NONE),
      sourcedRow("Loyalty points", M8_LOYALTY, SH_LOYALTY, NONE, DK_LOYALTY_GROWTH, NONE),
      sourcedRow("Personalised products (buyer text and image upload)", M8_PERSONALISE, SH_PERSONALISE, NONE, NONE, NONE),
      sourcedRow("Design changes beyond theme settings", M8_DESIGN, SH_DESIGN, NONE, NONE, NONE),
      sourcedRow("Sell in person", M8_IN_STORE, SH_POS, NONE, NONE, NONE),
    ],
  },
  australia: {
    id: "australia",
    caption: "Mark8ly Studio, Shopify Basic and Big Cartel: price and features",
    currencyNote:
      "Mark8ly and Shopify prices in Australian dollars. Big Cartel prices in US dollars, as Big Cartel states them. Payment processing fees are excluded for every platform.",
    vendors: [SHOPIFY_AU, BC_PLATINUM, BC_DIAMOND],
    rows: [
      NO_CODE_DATA.australia,
      { label: "Monthly price", values: ["A$29", "A$56", "US$15", "US$30"] },
      {
        label: "Yearly price",
        values: ["A$278 (A$23.17 a month)", "A$42 a month, billed yearly", "US$144", "US$288"],
      },
      { label: "Free trial", values: ["90 days", "3 days", "7 days", N] },
      { label: "Platform fee per sale", values: ["None", "2% with a third-party gateway", "None", "None"] },
      { label: "Products", values: ["Unlimited", "Unlimited", "50", "500"] },
      { label: "Images per product", values: ["25", N, "5", "25"] },
      { label: "Custom domain", values: [Y, Y, Y, Y] },
      { label: "Discount codes", values: [Y, Y, Y, Y] },
      { label: "Gift cards", values: [Y, Y, N, N] },
      { label: "Email marketing", values: [M8_EMAIL, Y, "Via an integration", "Via an integration"] },
      { label: "Shipping labels", values: [Y, Y, Y, Y] },
      sourcedRow("Reviews", M8_REVIEWS, SH_REVIEWS, BC_REVIEWS, BC_REVIEWS),
      sourcedRow("Loyalty points", M8_LOYALTY, SH_LOYALTY, NONE, NONE),
      sourcedRow("Personalised products (buyer text and image upload)", M8_PERSONALISE, SH_PERSONALISE, NONE, NONE),
      sourcedRow("Design changes beyond theme settings", M8_DESIGN, SH_DESIGN, BC_DESIGN, BC_DESIGN),
      sourcedRow("Sell in person", M8_IN_STORE, SH_POS, BC_POS, BC_POS),
    ],
  },
};

/* ---------- India: what you actually pay ---------- */

/** Average order value the worked example assumes, in rupees. */
export const INDIA_AOV = 1000;
export const INDIA_SALES = [10_000, 30_000, 50_000, 200_000] as const;

export interface FeeModel {
  name: string;
  /** Monthly plan fee in rupees. */
  plan: number;
  pct: number;
  perOrder: number;
  capPerOrder?: number;
}

const FEE_MODELS: ReadonlyArray<FeeModel> = [
  { name: "Mark8ly Studio", plan: 1299, pct: 0, perOrder: 0 },
  { name: "Shopify Basic", plan: 1994, pct: 0.02, perOrder: 0 },
  { name: "Dukaan Starter", plan: 299, pct: 0.0399, perOrder: 0, capPerOrder: 200 },
  { name: "Dukaan Growth", plan: 999, pct: 0.0199, perOrder: 0, capPerOrder: 200 },
  // Yearly only: ₹6,999 / 12.
  { name: "Instamojo Starter", plan: 6999 / 12, pct: 0.05, perOrder: 3 },
];

/** Plan fee plus per-order platform fee for a month of `sales` rupees. */
export function monthlyCost(model: FeeModel, sales: number, aov = INDIA_AOV): number {
  const orders = sales / aov;
  const perOrderFee = Math.min(aov * model.pct, model.capPerOrder ?? Infinity) + model.perOrder;
  return Math.round(model.plan + orders * perOrderFee);
}

export const INDIA_COST_TABLE = {
  caption: "Plan fee plus per-order platform fee, by monthly sales",
  salesColumns: INDIA_SALES,
  rows: FEE_MODELS.map((m) => ({
    name: m.name,
    costs: INDIA_SALES.map((s) => monthlyCost(m, s)),
  })),
  note: `Assumes an average order of ₹${INDIA_AOV.toLocaleString("en-IN")}. Plans at their monthly price, except Instamojo, which bills yearly (₹6,999, shown per month). Payment gateway fees and GST are excluded, except that Instamojo's 5% + ₹3 already includes its built-in gateway.`,
};

export function allVendors(): Vendor[] {
  return Object.values(REGIONS).flatMap((r) => [...r.vendors]);
}
