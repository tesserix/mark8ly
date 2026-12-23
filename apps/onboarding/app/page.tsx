import type { Metadata } from "next";
import Image from "next/image";
import Link from "next/link";
import { FaqAccordion } from "@repo/ui/faq-accordion";
import { MOBILE_ADMIN_APP_LINKS } from "@repo/ui/app-store-badges";
import {
  SHARED_PRICING_CATALOGUE,
  getPlanPrice,
  type Currency,
  type PlanId,
  type SharedPlan,
} from "@repo/ui/subscription";

import { Header } from "@/components/marketing/Header";
import { Footer } from "@/components/marketing/Footer";
import { Pricing } from "@/components/marketing/Pricing";
import { Testimonials } from "@/components/marketing/Testimonials";
import { PRERENDER_CURRENCY } from "@/lib/geo/currency";
import {
  DEMO_STORE_URL,
  HERO,
  HOME_DESCRIPTION,
  HOME_TITLE,
} from "@/lib/copy/home";

const SITE_URL = "https://mark8ly.com";

/* ============================================================
   Homepage metadata. The root layout supplies the site-wide
   defaults; this overrides them for `/` specifically so the
   highest-traffic page has its own description rather than
   inheriting the generic one.

   `title.absolute` bypasses the root `%s · Mark8ly` template —
   without it the rendered title reads "Mark8ly — … · Mark8ly".
   ============================================================ */

export const metadata: Metadata = {
  // Title, H1 and OG title share one message (lib/copy/home.ts) so
  // search results and link previews match the page.
  title: { absolute: HOME_TITLE },
  description: HOME_DESCRIPTION,
  alternates: {
    canonical: "/",
  },
  // Page-level openGraph replaces the layout's object wholesale, so the
  // site fields are restated here.
  openGraph: {
    type: "website",
    url: SITE_URL,
    siteName: "Mark8ly",
    title: HERO.title,
    description: HOME_DESCRIPTION,
  },
  twitter: {
    card: "summary_large_image",
    title: HERO.title,
    description: HOME_DESCRIPTION,
    creator: "@mark8ly",
  },
};

/* ============================================================
   Homepage structured data.

   Two graphs: the product itself (SoftwareApplication, with the
   plan line-up as an AggregateOffer) and the FAQ. The guides and
   the SEO landing pages already emit Article/FAQPage; the
   homepage — the page most likely to be cited in an AI answer —
   previously emitted none, so pricing and plan facts were only
   available as prose.

   Prices are derived from SHARED_PRICING_CATALOGUE rather than
   hardcoded, so the schema can never drift from the numbers the
   Pricing section actually renders. Google requires structured
   data to match visible content; a hardcoded price here would
   silently become a mismatch the next time pricing moves.
   ============================================================ */

const PLAN_NAMES: Record<PlanId, string> = {
  starter: "Studio",
  studio: "Studio Plus",
  pro: "Studio Pro",
};

/** Catalogue amounts are minor units (cents/paise); schema.org wants major. */
function toMajorUnits(minorUnits: number): string {
  return (minorUnits / 100).toFixed(2);
}

/**
 * The companion admin app, described only in terms of the stores that
 * actually resolve today. Play is live; the iOS listing is still in
 * review and `MOBILE_ADMIN_APP_LINKS.ios` is deliberately empty until
 * it clears — an indexed `installUrl` pointing at an unpublished
 * listing is a crawlable 404, and claiming `operatingSystem: "iOS"`
 * for an app nobody can install is a false claim in the graph.
 *
 * Both fields derive from the same constant the store badges render
 * from, so filling in the iOS URL switches on the badge and the
 * structured data together, with no second edit here.
 */
function describeMobileApp(): {
  installUrls: string[];
  operatingSystems: string[];
} {
  const ios = MOBILE_ADMIN_APP_LINKS.ios.trim();
  const android = MOBILE_ADMIN_APP_LINKS.android.trim();
  return {
    installUrls: [ios, android].filter(Boolean),
    operatingSystems: [ios ? "iOS" : "", android ? "Android" : ""].filter(
      Boolean,
    ),
  };
}

/**
 * Resolves a plan's price alongside the currency it is actually
 * denominated in. `getPlanPrice` silently falls back to USD for an
 * unlisted currency, which would otherwise let us label a USD amount
 * with the requested currency's code — a wrong price in the schema.
 */
function resolvePricedPlan(
  plan: SharedPlan,
  currency: Currency,
): { monthly: number; annualMonthly: number; priceCurrency: Currency } {
  const { price, currency: priceCurrency } = getPlanPrice(plan, currency);
  return {
    monthly: price.monthly,
    annualMonthly: price.annualMonthlyEquivalent,
    priceCurrency,
  };
}

/**
 * The schema currency is fixed at PRERENDER_CURRENCY rather than the
 * visitor's, and that is the honest description of what this page is:
 * `/` is statically prerendered, so there is exactly one HTML document
 * and it can only carry one price.
 *
 * Nothing is lost. The dynamic render this replaced resolved crawlers to
 * their own egress location, which meant the "localised" structured data
 * was one fixed currency (AUD, from the Sydney pod) in practice — it just
 * cost full edge caching to produce. A fixed, USD-denominated graph that
 * matches the prerendered visible prices satisfies Google's
 * structured-data-must-match-visible-content rule for the document the
 * crawler actually receives.
 *
 * No price specification carries a tax disclosure, AUD included: Tesserix is
 * not GST-registered, so no GST is charged and none may be disclosed — the
 * figure in the markup is what the buyer pays. It returns if we register
 * (#699); until then every currency stays silent rather than asserting an
 * exclusivity that implies a charge we never make.
 */
function buildHomeJsonLd(currency: Currency) {
  // Studio (id starter) is the only public plan; the catalogue still prices the
  // hand-set tiers, which must not appear in structured data.
  const pricedPlans = SHARED_PRICING_CATALOGUE.plans
    .filter((plan) => plan.id === "starter")
    .map((plan) => ({
    id: plan.id,
    ...resolvePricedPlan(plan, currency),
  }));

  // Every plan resolves to the same currency (the catalogue defines a
  // full row per currency), so the aggregate can take the first one.
  const priceCurrency = pricedPlans[0]?.priceCurrency ?? "USD";

  // Both billing cadences are offered on the page, and the toggle
  // defaults to annual — so the headline a visitor first sees is the
  // annual-billed per-month equivalent, not the monthly rate. Emit an
  // Offer for each cadence, all expressed per-month so the aggregate
  // range stays coherent and matches whichever toggle state is shown.
  const monthlyAmounts = pricedPlans.flatMap((p) => [
    p.monthly,
    p.annualMonthly,
  ]);

  const mobileApp = describeMobileApp();

  return {
    "@context": "https://schema.org",
    "@graph": [
      {
        "@type": "SoftwareApplication",
        "@id": `${SITE_URL}#software`,
        name: "Mark8ly",
        applicationCategory: "BusinessApplication",
        applicationSubCategory: "Ecommerce platform",
        operatingSystem: "Web",
        url: SITE_URL,
        publisher: { "@id": `${SITE_URL}#organization` },
        offers: {
          "@type": "AggregateOffer",
          priceCurrency,
          lowPrice: toMajorUnits(Math.min(...monthlyAmounts)),
          highPrice: toMajorUnits(Math.max(...monthlyAmounts)),
          offerCount: pricedPlans.length * 2,
          offers: pricedPlans.flatMap((plan) => [
            {
              "@type": "Offer",
              name: `${PLAN_NAMES[plan.id]} (billed yearly)`,
              price: toMajorUnits(plan.annualMonthly),
              priceCurrency: plan.priceCurrency,
              category: "SubscriptionPlan",
              priceSpecification: {
                "@type": "UnitPriceSpecification",
                price: toMajorUnits(plan.annualMonthly),
                priceCurrency: plan.priceCurrency,
                unitText: "MONTH",
                billingDuration: 12,
              },
            },
            {
              "@type": "Offer",
              name: `${PLAN_NAMES[plan.id]} (billed monthly)`,
              price: toMajorUnits(plan.monthly),
              priceCurrency: plan.priceCurrency,
              category: "SubscriptionPlan",
              priceSpecification: {
                "@type": "UnitPriceSpecification",
                price: toMajorUnits(plan.monthly),
                priceCurrency: plan.priceCurrency,
                unitText: "MONTH",
                billingDuration: 1,
              },
            },
          ]),
        },
      },
      // Only claimed once at least one store listing resolves. With no
      // live platform this node drops out entirely rather than
      // describing an app nobody can install.
      ...(mobileApp.installUrls.length > 0
        ? [
            {
              "@type": "MobileApplication",
              "@id": `${SITE_URL}#mobile-app`,
              name: "Mark8ly Admin",
              applicationCategory: "BusinessApplication",
              operatingSystem: mobileApp.operatingSystems.join(", "),
              description:
                "Run your Mark8ly store from your phone — orders, " +
                "products, inventory, and customers.",
              publisher: { "@id": `${SITE_URL}#organization` },
              // The companion app to the platform itself, not a
              // separate product.
              isPartOf: { "@id": `${SITE_URL}#software` },
              installUrl: mobileApp.installUrls,
              offers: {
                "@type": "Offer",
                // Free to install; running a store on it needs a plan,
                // which the AggregateOffer above prices.
                price: "0",
                priceCurrency,
              },
            },
          ]
        : []),
      {
        "@type": "VideoObject",
        "@id": `${SITE_URL}#tour`,
        name: "How Mark8ly works",
        description:
          "How Mark8ly works: free help setting up your shop, the four steps to get started, " +
          "and 90 days free. Presented by Prutha, Mark8ly's AI-generated guide.",
        thumbnailUrl: `${SITE_URL}/video/mark8ly-guided-onboarding-v4.jpg`,
        contentUrl: `${SITE_URL}/video/mark8ly-guided-onboarding-v4.mp4`,
        duration: "PT67S",
        uploadDate: "2026-12-24T00:00:00+11:00",
      },
      {
        "@type": "FAQPage",
        "@id": `${SITE_URL}#faq`,
        // Built from the same `faqItems` the accordion renders, so the
        // schema and the visible answers cannot diverge.
        mainEntity: faqItems.map((item) => ({
          "@type": "Question",
          name: item.question,
          acceptedAnswer: { "@type": "Answer", text: item.answer },
        })),
      },
    ],
  };
}

/**
 * Marketing landing page.
 *
 * Server Component, and deliberately a statically prerendered one:
 * it touches no request-scoped API, so Next can emit it at build
 * time and Cloudflare can cache it at the edge. Anything that
 * needs the visitor (currency, today) belongs in a client island —
 * see lib/geo/currency.ts. Adding a `cookies()`, `headers()`, or
 * `searchParams` read here silently costs every visitor a
 * round-trip to a single pod in Sydney (#597).
 *
 * The client islands are the testimonials, the Pricing section
 * and the FAQ accordion. Everything else is static markup so
 * the JS bundle on the highest-traffic page stays close to zero.
 *
 * Layout philosophy: editorial, left-aligned, asymmetric. No
 * card grids. No icon tiles above headings. No hero metric
 * strips. The serif (Source Serif 4) carries the weight; one
 * moss accent does the work color used to do.
 */
export default function HomePage() {
  return (
    <div className="bg-background text-foreground">
      <script
        type="application/ld+json"
        // Serialised from our own static catalogue and copy — no user
        // input reaches this. `<` is escaped as a matter of habit,
        // matching app/guides/[slug]/page.tsx.
        dangerouslySetInnerHTML={{
          __html: JSON.stringify(buildHomeJsonLd(PRERENDER_CURRENCY)).replace(
            /</g,
            "\\u003c",
          ),
        }}
      />

      <Header />

      <main id="main">
        <Hero />
        <HowItWorks />
        <Testimonials />
        <Pricing catalogue={SHARED_PRICING_CATALOGUE} />
        <Faq />
        <FinalCta />
      </main>

      <Footer />
    </div>
  );
}

/* ============================================================
   Hero
   ------------------------------------------------------------
   Says what the product is before anything about the brand: first-time
   visitors could not tell what the site was for. The product film sits
   beside it, behind a poster from the guided onboarding explainer.
   ============================================================ */

function Hero() {
  return (
    <section className="relative overflow-hidden">
      <div className="mx-auto grid max-w-6xl gap-10 px-6 pb-16 pt-8 sm:pt-16 lg:grid-cols-2 lg:items-center lg:gap-12 lg:pb-24 lg:pt-20">
        <div>
          <h1 className="font-serif text-4xl font-medium leading-[1.05] tracking-[-0.025em] text-foreground sm:text-5xl sm:leading-[1.02] lg:text-[3.5rem]">
            {HERO.title}
          </h1>
          <p className="mt-5 max-w-xl text-lg leading-[1.5] text-foreground-secondary">
            {HERO.subtitle}
          </p>

          {/* TODO(setup-help): this CTA read "Start with free setup help"
              with a "We’ll help you set up your first listing" line above
              it. Restore both once the setup-help service is defined. */}
          <div className="mt-8 flex flex-wrap items-center gap-x-8 gap-y-4">
            <Link
              href="/onboarding"
              className="inline-flex h-12 items-center rounded-md bg-primary px-6 text-base font-medium text-primary-foreground hover:bg-primary-hover"
            >
              Start free
            </Link>
            {DEMO_STORE_URL && (
              <Link href={DEMO_STORE_URL} className="btn-ghost">
                See an example shop
              </Link>
            )}
          </div>

          <p className="mt-5 text-base text-foreground">{HERO.terms}</p>
        </div>

        <figure>
          <div className="relative aspect-video overflow-hidden rounded-lg bg-paper-100 ring-1 ring-border-subtle">
            <video
              controls
              playsInline
              preload="metadata"
              poster="/video/mark8ly-guided-onboarding-v4.jpg"
              className="absolute inset-0 h-full w-full object-cover"
              aria-label="How Mark8ly works: free help setting up your shop, the four steps to get started, and 90 days free"
            >
              <source src="/video/mark8ly-guided-onboarding-v4.mp4" type="video/mp4" />
              <track
                kind="captions"
                src="/video/mark8ly-guided-onboarding-v4.en.vtt"
                srcLang="en"
                label="English"
              />
            </video>
          </div>
          <figcaption className="mt-3 text-sm text-foreground-secondary">
            How it works · 67-second video
          </figcaption>
          <p className="mt-1 text-xs text-foreground-secondary">
            Prutha is Mark8ly&apos;s AI-generated guide. Screens are from a Mark8ly demo store, edited for clarity.
          </p>
          <p className="mt-2 text-sm">
            <Link href="/guides/how-to-start-an-online-store" className="text-foreground underline underline-offset-4 hover:no-underline">
              New to selling online? Read how to start an online store →
            </Link>
          </p>
        </figure>
      </div>

      <div className="rule mx-auto max-w-6xl" />
    </section>
  );
}

/* ============================================================
   How it works — three steps, numbered, left-aligned, narrow
   measure. One short line each; ends at the first order.
   ============================================================ */

function HowItWorks() {
  const steps = [
    {
      number: "01",
      title: "Add your products.",
      image: "/steps/add-products.jpg",
      imageAlt: "A seller photographing a ceramic mug on linen with a phone",
      body: "Photos, prices and stock.",
    },
    {
      number: "02",
      title: "Share your store.",
      image: "/steps/share-store.jpg",
      imageAlt: "A woman at a cafe table sending a link from her phone",
      body: "Send customers your shop link.",
    },
    {
      number: "03",
      title: "Receive and dispatch orders.",
      image: "/steps/dispatch-orders.jpg",
      imageAlt: "A seller packing a folded linen shirt into a mailer box",
      body: "Orders land in your dashboard, paid and ready to pack.",
    },
  ];

  return (
    <section
      id="how-it-works"
      className="border-t border-border-subtle py-16 sm:py-24"
    >
      <div className="mx-auto max-w-6xl px-6">
        <div className="max-w-2xl">
          <p className="eyebrow mb-5">How it works</p>
          <h2 className="font-serif text-4xl font-medium leading-[1.05] tracking-[-0.02em] text-foreground">
            Three steps to your first order.
          </h2>
        </div>

        <ol className="mt-12 grid gap-10 sm:grid-cols-3 sm:gap-8">
          {steps.map((step) => (
            // On a phone each step is a row, small photo beside the text,
            // so all three fit on one screen.
            <li key={step.number} className="flex gap-5 sm:block">
              <div className="relative h-24 w-24 shrink-0 overflow-hidden rounded-lg bg-paper-100 sm:mb-6 sm:aspect-[4/3] sm:h-auto sm:w-auto">
                <Image
                  src={step.image}
                  alt={step.imageAlt}
                  fill
                  sizes="(min-width: 640px) 33vw, 96px"
                  className="object-cover"
                />
              </div>
              <div>
                <p className="font-serif text-xl text-moss-700 sm:text-3xl">
                  {step.number}
                </p>
                <h3 className="mt-1 font-serif text-xl leading-[1.2] text-foreground sm:mt-4">
                  {step.title}
                </h3>
                <p className="mt-1 text-foreground-secondary leading-relaxed sm:mt-3">
                  {step.body}
                </p>
              </div>
            </li>
          ))}
        </ol>
        {/* The step photos are AI-generated scenes, not customers; say so
            rather than let them read as merchant proof. */}
        <p className="mt-8 text-xs text-foreground-tertiary">
          Step photos are AI-generated illustrations.
        </p>
      </div>
    </section>
  );
}

/* ============================================================
   FAQ — accessible accordion via @repo/ui island. The only
   client component on this page.
   ============================================================ */

const faqItems = [
  {
    question: "I’m not technical. Can I still use this?",
    answer:
      "Yes — that’s the entire point. If you can write an email, you can run a store on Mark8ly. And if you get stuck, real humans answer real messages.",
  },
  {
    question: "What happens after the ninety-day free trial?",
    answer:
      "There is one plan, Studio, paid monthly or yearly. The Pricing section above shows it in your currency. No added transaction fees from Mark8ly, ever. You can cancel any time and take your data with you.",
  },
  {
    question: "What does Mark8ly take from each sale?",
    answer:
      "Nothing. Standard processor rates apply — that’s your payment provider’s fee, not ours. Mark8ly adds no platform fee on top.",
  },
  {
    question: "Is there a limit on products?",
    answer:
      "No. Studio includes unlimited products and orders — add as many products, photos, and variants as you like. Studio includes one storefront. If you need more storefronts, more campaign emails or your own branded app, talk to us.",
  },
  {
    question: "Can I leave?",
    answer:
      "Whenever you like. Export your products, customers, and orders in one click and take everything with you. No hard feelings.",
  },
];

function Faq() {
  return (
    <section id="faq" className="border-t border-border-subtle py-16 sm:py-24">
      <div className="mx-auto max-w-6xl px-6">
        <div className="grid gap-12 lg:grid-cols-[1fr_2fr] lg:gap-16">
          <div className="lg:sticky lg:top-32 lg:self-start">
            <p className="eyebrow mb-5">Anticipated</p>
            <h2 className="font-serif text-4xl font-medium leading-[1.05] tracking-[-0.02em] text-foreground">
              Questions, answered.
            </h2>
          </div>
          <FaqAccordion items={faqItems} className="border-t border-border-subtle" />
        </div>
      </div>
    </section>
  );
}

/* ============================================================
   Final CTA — full-width ink panel. Single confident sentence
   in serif, single CTA and the same trial terms as the hero.
   ============================================================ */

function FinalCta() {
  return (
    <section className="border-t border-border-subtle bg-ink-900 py-20 text-paper-50 sm:py-28">
      <div className="mx-auto max-w-5xl px-6 text-left">
        <p className="eyebrow text-paper-400">Ready when you are</p>
        <h2 className="mt-6 font-serif text-5xl font-medium leading-[1.02] tracking-[-0.025em] text-paper-50">
          Open your shop{" "}
          <br />
          this afternoon.
        </h2>
        {/* TODO(setup-help): this CTA read "Start with free setup help"
            with a "We’ll help you set up your first listing" line above
            it. Restore both once the setup-help service is defined. */}
        <div className="mt-10 flex flex-wrap items-center gap-x-8 gap-y-4">
          <Link
            href="/onboarding"
            className="inline-flex h-12 items-center rounded-md bg-paper-50 px-6 text-base font-medium text-ink-900 hover:bg-paper-100"
          >
            Start free
          </Link>
          <Link
            href="/#pricing"
            className="text-paper-300 underline decoration-paper-600 underline-offset-4 hover:text-paper-50"
          >
            Review the pricing first
          </Link>
        </div>
        <p className="mt-8 text-sm text-paper-300">
          {HERO.terms}
        </p>
      </div>
    </section>
  );
}
