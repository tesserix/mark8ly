import { noAccess } from "@/components/layout/NoAccess";
import Link from "next/link";

import { canView } from "@/lib/auth/page-access";
import { assistedSetupCopy } from "@/lib/copy/assistedSetup";
import { getServerSessionContext } from "@/lib/auth/serverSession";
import { getArticles } from "@/lib/help";
import { HelpSearch } from "@/components/support/HelpSearch";
import { recordedVideos } from "@repo/ui/howto";
import { HowToVideosSection } from "@/components/support/HowToVideosSection";
import { HelpCategoryGrid } from "@/components/support/HelpCategoryGrid";

export default async function HelpCenterPage() {
  const denied = await noAccess("/support/help");
  if (denied) return denied;

  const {
    tenantName,
    email,
    role,
    memberships,
    tenantId,
  } = await getServerSessionContext();

  const articles = getArticles();

  // Build category data
  const categoryMap = new Map<
    string,
    { count: number; firstSlug: string }
  >();
  for (const article of articles) {
    const existing = categoryMap.get(article.category);
    if (existing) {
      categoryMap.set(article.category, {
        count: existing.count + 1,
        firstSlug: existing.firstSlug,
      });
    } else {
      categoryMap.set(article.category, {
        count: 1,
        firstSlug: article.slug,
      });
    }
  }

  const categories = Array.from(categoryMap.entries()).map(
    ([name, data]) => ({
      name,
      count: data.count,
      firstSlug: data.firstSlug,
    }),
  );

  // Featured: first 5 articles by order
  const featured = articles.slice(0, 5);
  const videos = recordedVideos();

  return (
    <div className="mx-auto w-full max-w-5xl space-y-14">
      <header className="space-y-5">
        <p className="eyebrow">Support</p>
        <h1 className="font-serif text-5xl font-medium tracking-tight text-foreground sm:text-[3.5rem]">
          Help Center
        </h1>
        <p className="max-w-2xl text-base leading-7 text-foreground-secondary">
          Find answers, guides, and best practices for running your store on
          Mark8ly.
        </p>
        <HelpSearch articles={articles} />
        {canView(role, assistedSetupCopy.href) && (
          <Link href={assistedSetupCopy.href} className="inline-block text-sm font-medium text-[color:var(--moss-700)] underline-offset-4 hover:underline">
            {assistedSetupCopy.helpLink}
          </Link>
        )}
      </header>

      <HowToVideosSection videos={videos} />

      {/* Categories */}
      <section>
        <h2 className="font-serif text-2xl font-medium text-foreground">
          Browse by category
        </h2>
        <div className="mt-6">
          <HelpCategoryGrid categories={categories} />
        </div>
      </section>

      {/* Featured articles */}
      <section className="border-t border-border-subtle pt-10">
        <h2 className="font-serif text-2xl font-medium text-foreground">
          Popular articles
        </h2>
        <ul className="mt-6 divide-y divide-border-subtle" role="list">
          {featured.map((article) => (
            <li key={article.slug}>
              <Link
                href={`/support/help/${article.slug}`}
                className="group block min-h-[44px] py-5 transition-colors hover:bg-paper-100"
              >
                <div className="flex items-start justify-between gap-4">
                  <div>
                    <p className="text-base font-medium text-foreground group-hover:text-[color:var(--moss-700)]">
                      {article.title}
                    </p>
                    <p className="mt-1 text-xs uppercase tracking-[0.16em] text-foreground-tertiary">
                      {article.category}
                    </p>
                  </div>
                  <span className="shrink-0 self-center text-sm text-[color:var(--moss-700)] opacity-0 transition-opacity group-hover:opacity-100">
                    Read &rarr;
                  </span>
                </div>
              </Link>
            </li>
          ))}
        </ul>
      </section>
    </div>
  );
}
