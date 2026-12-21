// Merchant-facing release notes, newest first. One entry per production release; add a new
// entry at the top in the PR that ships with the promotion. Plain words, no internals.
// shortcut: a file, not the console-managed notes in docs/superpowers/specs/2026-12-21-release-notes-design.md; move there after launch.

export interface Release {
  /** vYYYY.MM.DD of the production promotion, with .2, .3 for a second one that day. */
  version: string;
  /** ISO date shown to merchants. */
  date: string;
  title: string;
  summary: string;
  highlights: { title: string; body: string }[];
}

export const RELEASES: Release[] = [
  {
    version: "v2026.12.22",
    date: "2026-12-22",
    title: "Welcome to Mark8ly",
    summary: "Everything you need to run your online store, in one place.",
    highlights: [
      { title: "Your online store", body: "Products with variants and images, your branding, your own pages, and a custom domain when you are ready." },
      { title: "Get paid", body: "Take card payments through Stripe, or Razorpay in India. Refunds, receipts and tax invoices are handled for you." },
      { title: "Ship orders", body: "Live carrier rates at checkout, labels and tracking with ShipStation, Shippit, Delhivery and Shiprocket." },
      { title: "Grow your sales", body: "Coupons, gift cards, loyalty points, reviews, wishlists and back-in-stock alerts." },
      { title: "Sell in person", body: "Ring up in-store sales from the same stock as your online store." },
      { title: "Help when you need it", body: "Raise a ticket, ask us to set up your store for you, or suggest a feature. We read every request." },
    ],
  },
];

export const currentRelease: Release = RELEASES[0]!;
