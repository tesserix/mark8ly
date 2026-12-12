import type { Metadata } from "next";

import { ComparisonTable } from "@/components/marketing/ComparisonTable";
import { SeoLanding } from "@/components/marketing/SeoLanding";

export const metadata: Metadata = {
  title: "Sell Online in Australia, No Platform Fees",
  description:
    "Sell online in Australia with a designer storefront, your own domain, no platform fee on sales and 90 days free. Prices in Australian dollars, compared with Shopify and Big Cartel.",
  alternates: { canonical: "/sell-online-australia" },
  openGraph: {
    title: "Sell online in Australia — no platform fees, 90 days free",
    description:
      "A$29 a month after a 90-day free trial. No platform fee on your sales. Compared side by side with Shopify and Big Cartel.",
    url: "https://mark8ly.com/sell-online-australia",
  },
};

export default function SellOnlineAustraliaPage() {
  return (
    <SeoLanding
      path="/sell-online-australia"
      eyebrow="Sell online in Australia"
      title={
        <>
          Sell online in Australia,
          <br />
          priced in your dollars.
        </>
      }
      lede="Mark8ly is an online-store builder with no platform fee on your sales, your own domain, and ninety days to try it free. Plans are priced in Australian dollars."
      intro={[
        "If you are choosing a platform for an Australian shop, the numbers worth comparing are the monthly price, the trial, and whether the platform takes a cut of each sale on top of your payment processor.",
        "Mark8ly Studio is A$29 a month, or A$278 for the year, after a 90-day free trial. There is no platform fee on your sales; you pay only your payment processor’s standard rate.",
        "The table below sets that against Shopify Basic and Big Cartel, using each company’s own pricing page, with the date we checked and a link to every source.",
      ]}
      competitorName="Shopify"
      comparisonNote="Shopify figures are for its Basic plan, from shopify.com/au/pricing. Standard payment processor rates apply on both platforms."
      comparison={[
        { label: "Free to try", mark8ly: "90 days", them: "3 days" },
        { label: "Monthly price", mark8ly: "A$29", them: "A$56" },
        {
          label: "Yearly price",
          mark8ly: "A$278 (A$23.17 a month)",
          them: "A$42 a month, billed yearly",
        },
        {
          label: "Platform fee per sale",
          mark8ly: "None",
          them: "2% when using a third-party payment provider",
        },
      ]}
      featureTable={<ComparisonTable region="australia" />}
      sections={[
        {
          heading: "No platform fee, in plain terms",
          body: [
            "Every sale on Mark8ly costs you what your payment processor charges and nothing more. There is no percentage and no per-order surcharge from us.",
            "Shopify’s pricing page lists a 2% fee on Basic when you use a third-party payment provider instead of Shopify Payments. If you use Shopify Payments that fee does not apply, so the right comparison depends on the processor you choose.",
          ],
        },
        {
          heading: "A storefront that looks like a brand",
          body: [
            "The default Mark8ly storefront is editorial: considered typography, generous space, and product pages that make each item look worth buying, with no theme licence or design fee.",
            "Connect your own domain so customers land on your brand rather than a platform subdomain.",
          ],
        },
        {
          heading: "Start today, keep everything",
          body: [
            "You do not need a developer. If you can write an email, you can set up a store in an afternoon, and real people answer when you get stuck.",
            "It is your shop: export your products, customers and orders in one click whenever you want.",
          ],
        },
      ]}
      faq={[
        {
          question: "What does Mark8ly cost in Australia?",
          answer:
            "After a 90-day free trial, Studio is A$29 a month or A$278 for the year. There is no platform fee on your sales; you pay only your payment processor’s standard rate.",
        },
        {
          question: "How does that compare with Shopify?",
          answer:
            "Shopify Basic is A$56 a month, or A$42 a month billed yearly, with a 3-day trial, according to shopify.com/au/pricing on 8 December 2026. It lists a 2% fee when you use a third-party payment provider. Prices change, so check Shopify before you decide.",
        },
        {
          question: "Can I use my own domain?",
          answer:
            "Yes. Connect your own domain so customers always land on your brand.",
        },
        {
          question: "Do I need technical skills to set up?",
          answer:
            "No. You can set up a store in an afternoon, and real people help if you get stuck.",
        },
      ]}
      ctaHeading={
        <>
          Start selling
          <br />
          across Australia today.
        </>
      }
      ctaBody="No platform fees. Ninety days free, no card required."
    />
  );
}
