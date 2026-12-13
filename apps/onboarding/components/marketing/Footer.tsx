import Link from "next/link";

import { MailLink } from "@repo/ui/mail-link";

interface FooterColumnProps {
  title: string;
  links: Array<{ href: string; label: string }>;
}

/**
 * Marketing footer.
 *
 * Editorial layout: brand block left, three link columns right.
 * Solid ink background — the only place on the site where the
 * deep ink color dominates, used as a visual full-stop after
 * every page. Pure server component.
 */
export function Footer() {
  const currentYear = new Date().getFullYear();

  return (
    <footer className="bg-ink-900 text-paper-300">
      <div className="mx-auto max-w-6xl px-6 py-20">
        <div className="grid gap-12 md:grid-cols-[1.4fr_3fr]">
          <div>
            <Link
              href="/"
              aria-label="Mark8ly — home"
              className="inline-flex items-center text-paper-50"
            >
              <span className="font-serif text-3xl font-medium tracking-[-0.025em]">
                mark8ly
              </span>
            </Link>
            <p className="mt-5 max-w-sm text-[0.9375rem] leading-relaxed text-paper-400">
              Online shops for independent sellers. Take orders and
              payments on your own store, and keep your margins for
              yourself.
            </p>
          </div>

          <div className="grid grid-cols-2 gap-10 sm:grid-cols-3 lg:grid-cols-5">
            <FooterColumn
              title="Product"
              links={[
                { href: "/#how-it-works", label: "How it works" },
                { href: "/#pricing", label: "Pricing" },
                { href: "/integrations", label: "Integrations" },
              ]}
            />
            <FooterColumn
              title="Compare"
              links={[
                { href: "/shopify-alternative", label: "Shopify alternative" },
                { href: "/etsy-alternative", label: "Etsy alternative" },
                { href: "/ecommerce-for-makers", label: "For makers" },
                { href: "/sell-online-india", label: "Sell in India" },
                { href: "/sell-online-australia", label: "Sell in Australia" },
              ]}
            />
            <FooterColumn
              title="Resources"
              links={[
                { href: "/help", label: "Help" },
                { href: "/guides", label: "Guides" },
                { href: "/blog", label: "Journal" },
                { href: "/#faq", label: "Questions" },
              ]}
            />
            <FooterColumn
              title="Company"
              links={[
                { href: "/about", label: "About" },
                { href: "/contact", label: "Contact" },
              ]}
            />
            <FooterColumn
              title="Legal"
              links={[
                { href: "/privacy", label: "Privacy" },
                { href: "/terms", label: "Terms" },
                { href: "/delete-account", label: "Delete account" },
                { href: "/cookies", label: "Cookies" },
                { href: "/acceptable-use", label: "Acceptable use" },
                { href: "/refunds", label: "Refunds" },
                { href: "/security", label: "Security" },
                { href: "/legal", label: "All policies" },
              ]}
            />
          </div>
        </div>

        <div className="mt-16 border-t border-paper-600/20 pt-8">
          <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
            <p className="text-sm text-paper-500">
              © {currentYear} Mark8ly · A Tesserix product
            </p>
            <MailLink
              email="hello@mark8ly.com"
              className="inline-flex h-11 items-center text-sm text-paper-400 hover:text-paper-50"
            />
          </div>
          {/* Operator disclosure. Named here so a merchant can match the entity
              on their invoice and settlement to the product they signed up to. */}
          <p className="mt-6 text-xs leading-relaxed text-paper-500">
            Tesserix Pty Ltd (ACN 694 070 865 · ABN 59 694 070 865)
          </p>
        </div>
      </div>
    </footer>
  );
}

/**
 * One labelled column of footer links.
 *
 * The column title is a <p>, NOT a heading. As an <h2> it sat in the same
 * document outline as real page content on every single page, so
 * heading-based extractors — including the ones AI systems use to segment a
 * document — ingested "Product", "Compare", "Legal" and friends as content
 * sections (tesserix/mark8ly#603).
 *
 * Dropping the heading must not drop the labelling, which is a genuine
 * accessibility affordance rather than decoration. So each column becomes
 * its own <nav> landmark named by that same visible text via
 * aria-labelledby: a screen-reader user still hears "Product navigation"
 * and can jump between the columns, while the outline stays clean. Several
 * labelled navs are the documented pattern for exactly this; several
 * unlabelled ones would not be.
 *
 * Do not restore the <h2>, and do not swap the aria-labelledby for a
 * visually-hidden duplicate of text that is already on screen.
 */
function FooterColumn({ title, links }: FooterColumnProps) {
  const labelId = `footer-nav-${title.toLowerCase().replace(/[^a-z0-9]+/g, "-")}`;

  return (
    <nav aria-labelledby={labelId}>
      <p
        id={labelId}
        className="mb-5 text-xs font-medium uppercase tracking-[0.16em] text-paper-50"
      >
        {title}
      </p>
      <ul className="space-y-3">
        {links.map((l) => (
          // Key on href alone, NOT `${href}-${label}`. React keys are
          // serialised into the RSC flight payload embedded in the page,
          // and Googlebot harvests URL-shaped strings out of it: a key of
          // "/blog-Journal" was crawled as a real path and returned 404.
          // Search Console had five of these (#147) — /blog-Journal,
          // /cookies-Cookies, /refunds-Refunds among them — and every
          // footer link was generating another one.
          //
          // href is already unique within a column, and if it ever does
          // leak into the payload it resolves to a real page instead of a
          // phantom 404. Don't reintroduce a composite key here.
          <li key={l.href}>
            <Link
              href={l.href}
              className="text-[0.9375rem] text-paper-400 hover:text-paper-50"
            >
              {l.label}
            </Link>
          </li>
        ))}
      </ul>
    </nav>
  );
}
