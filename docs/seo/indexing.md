# Marketing indexing and release checks

## Account setup (owner action)

1. In Google Search Console, add `mark8ly.com` as a **Domain** property.
   Publish the exact DNS TXT verification value Google supplies through the
   domain's DNS provider, then click Verify. Do not invent or commit a value.
2. Submit `https://mark8ly.com/sitemap.xml` under Sitemaps.
3. Inspect the Shopify and Etsy alternatives, India and Australia landing pages,
   and the UPI guide. Check Google's selected canonical and live URL test before
   requesting indexing. Requests do not guarantee inclusion.
4. Review Page indexing for discovered/crawled but not indexed URLs, duplicates,
   redirects, access failures and Google's selected canonical. Use these reports
   to decide whether the next fix is crawling, internal linking or content.
5. Verify the property in Bing Webmaster Tools (or import the verified Search
   Console property), then submit the same sitemap. The existing IndexNow
   integration complements this; it does not submit URLs to Google.

A `site:` search is a useful spot check, not an authoritative inventory of
indexed pages. Record the verified reports before claiming only one URL is
indexed. Monitor indexing and non-branded impressions weekly after submission.

## Release acceptance

Merged code and production are separate states. The www redirect is configured
in `infra/aws/sst.config.ts`, on the Onboarding site's domain. Publish through the
repository's normal release process; production promotion requires its existing
approval. Do not apply an unrelated Kubernetes or DNS change based on an older
hosting assumption.

After promotion, check both a deep path and a query string:

```sh
curl -sI 'https://www.mark8ly.com/guides?source=seo-check'
curl -sI 'https://mark8ly.com/guides'
curl -s 'https://mark8ly.com/robots.txt'
curl -s 'https://mark8ly.com/sitemap.xml'
```

The www response must be a permanent redirect (301 or 308), preserving the path
and query on the apex. The apex must return 200 without another host redirect.
A canonical tag alone does not satisfy this check.

Inspect the rendered HTML, including with JavaScript disabled:

- Every sitemap URL returns 200, has its own apex canonical and no `noindex`
  in a robots meta tag or `X-Robots-Tag` response header.
- Homepage navigation links to Guides; the footer links to the market and
  comparison pages. Guide/landing cross-links resolve to real pages.
- Guides contain Article and BreadcrumbList JSON-LD; landing pages contain
  FAQPage matching visible answers and BreadcrumbList. Validate representative
  pages in Google's Rich Results Test. Schema does not guarantee a rich result;
  Google generally limits FAQ rich results to authoritative health/government sites.
- Sitemap dates describe real content updates. India and Australia pages have
  different content, so they are not automatically hreflang alternates.
- Googlebot can crawl public pages. Existing AI policy allows retrieval crawlers
  and blocks training agents. Google-Extended does not control Google Search
  indexing; changing it is not a Google indexing fix.

Run PageSpeed Insights for mobile and desktop after release. Record LCP, CLS,
INP and whether field data exists; a fast TTFB alone does not establish Core Web
Vitals. Do not optimize JavaScript chunks without measurements.

## Observed production baseline: 12 December 2026

Read-only HTTP checks against all 24 URLs in the live sitemap found 200 responses,
matching canonicals, one H1 each, and no robots meta `noindex`. Article schema was
present on all five guides; FAQPage was present on all five landing pages.
The live sitemap already had per-page dates rather than generated timestamps.

`https://www.mark8ly.com` still returned 200. BreadcrumbList was absent from the
live guides and landing pages, although PR #1271 had already merged the redirect
configuration, cross-links and breadcrumbs. Recheck after production promotion;
these findings are not release acceptance. Search Console and Bing properties
were not yet verified, so actual index coverage was unverified.

## Ongoing content and authority

Prioritize specific seller problems: UPI checkout in India, costs of moving from
Etsy, and selling handmade products in Australia. Update the existing guides
with original screenshots, worked examples, verified pricing and primary-source
citations before creating overlapping pages. Word count is not a ranking gate.
Publish comparisons only when their claims and dates can be verified.

Directory submissions, community posts and merchant backlinks require genuine
accounts and editorial participation. They are not completed by an application
release. Avoid generating thin comparison pages or adding keyword-stuffed,
mandatory storefront backlinks as an indexing shortcut.
