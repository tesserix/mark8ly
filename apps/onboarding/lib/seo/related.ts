/**
 * Cross-links between the commercial landing pages and the guides.
 *
 * Before this, the landing pages and the guides were reachable from the
 * site-wide footer and the /guides hub, but never from each other. A
 * reader comparing us with Shopify had no path to "how to connect your
 * domain", and a reader of the UPI guide had no path to the India page.
 * That's a dead end for the reader, and it gives crawlers a weaker idea
 * of which pages belong together.
 *
 * Only list a link where the target answers a question the source page
 * raises. A list of every page on every page is the footer's job, and
 * already done there.
 */

import { GUIDES, type Guide } from "@/app/guides/guides";

export interface LandingPage {
  path: string;
  /** Link text, in the reader's words. */
  label: string;
  /** One line on what the page answers. */
  blurb: string;
}

export const LANDING_PAGES = {
  "/shopify-alternative": {
    path: "/shopify-alternative",
    label: "A Shopify alternative with no platform fees",
    blurb: "What Shopify charges on top of your gateway, and what we don't.",
  },
  "/etsy-alternative": {
    path: "/etsy-alternative",
    label: "An Etsy alternative for your own shop",
    blurb: "Your own domain, brand and customer list, without per-sale fees.",
  },
  "/ecommerce-for-makers": {
    path: "/ecommerce-for-makers",
    label: "Ecommerce for makers",
    blurb: "A storefront built for handmade and small-batch work.",
  },
  "/sell-online-india": {
    path: "/sell-online-india",
    label: "Sell online in India",
    blurb: "UPI, wallets and cards at one checkout, and the GST maths.",
  },
  "/sell-online-australia": {
    path: "/sell-online-australia",
    label: "Sell online in Australia",
    blurb: "Plans priced in Australian dollars, with no platform fee on sales.",
  },
} as const satisfies Record<string, LandingPage>;

export type LandingPath = keyof typeof LANDING_PAGES;

const GUIDES_FOR_LANDING: Record<LandingPath, ReadonlyArray<string>> = {
  "/shopify-alternative": [
    "how-to-start-an-online-store",
    "how-to-add-your-first-product",
    "how-to-connect-your-domain",
  ],
  "/etsy-alternative": [
    "how-to-price-handmade-products",
    "how-to-start-an-online-store",
    "how-to-connect-your-domain",
  ],
  "/ecommerce-for-makers": [
    "how-to-price-handmade-products",
    "how-to-add-your-first-product",
    "how-to-start-an-online-store",
  ],
  "/sell-online-india": [
    "accept-upi-payments-online",
    "how-to-start-an-online-store",
    "how-to-connect-your-domain",
  ],
  "/sell-online-australia": [
    "how-to-start-an-online-store",
    "how-to-price-handmade-products",
    "how-to-connect-your-domain",
  ],
};

const LANDING_FOR_GUIDE: Record<string, ReadonlyArray<LandingPath>> = {
  // Not the country pages: this guide is read everywhere, and two countries read as "only these".
  "how-to-start-an-online-store": [
    "/shopify-alternative",
    "/etsy-alternative",
    "/ecommerce-for-makers",
  ],
  "how-to-price-handmade-products": [
    "/ecommerce-for-makers",
    "/etsy-alternative",
  ],
  "accept-upi-payments-online": ["/sell-online-india"],
  "how-to-add-your-first-product": [
    "/shopify-alternative",
    "/ecommerce-for-makers",
  ],
  "how-to-connect-your-domain": ["/shopify-alternative", "/etsy-alternative"],
};

/** Guides to read next from a landing page, in the order listed. */
export function guidesForLanding(path: LandingPath): ReadonlyArray<Guide> {
  return GUIDES_FOR_LANDING[path].map((slug) => {
    const guide = GUIDES.find((g) => g.slug === slug);
    // A renamed or removed guide should fail the build, not ship a 404.
    if (!guide) throw new Error(`related: no guide with slug "${slug}"`);
    return guide;
  });
}

/** Landing pages a guide's reader is likely to want next. */
export function landingForGuide(slug: string): ReadonlyArray<LandingPage> {
  return (LANDING_FOR_GUIDE[slug] ?? []).map((path) => LANDING_PAGES[path]);
}
