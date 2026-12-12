import { SITE_URL } from "./site-json-ld";

export interface Crumb {
  name: string;
  /** Site-relative path, e.g. "/guides". "/" is the homepage. */
  path: string;
}

/**
 * schema.org BreadcrumbList for a page's position in the site.
 *
 * Google shows the trail in place of the raw URL in results, and it tells
 * crawlers which hub a page belongs to. URLs are absolute and match the
 * canonicals the pages render: the homepage is `https://mark8ly.com` with
 * no trailing slash, the same form the sitemap uses (tesserix/mark8ly#603).
 */
export function breadcrumbJsonLd(crumbs: ReadonlyArray<Crumb>) {
  return {
    "@context": "https://schema.org",
    "@type": "BreadcrumbList",
    itemListElement: crumbs.map((crumb, i) => ({
      "@type": "ListItem",
      position: i + 1,
      name: crumb.name,
      item: crumb.path === "/" ? SITE_URL : `${SITE_URL}${crumb.path}`,
    })),
  };
}

/** Serialised for a <script type="application/ld+json"> tag. */
export function jsonLdString(data: unknown): string {
  return JSON.stringify(data).replace(/</g, "\\u003c");
}
