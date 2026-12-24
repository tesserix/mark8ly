import { HeroSection } from "@/components/homepage/HeroSection";
import { SectionsRenderer } from "@/components/homepage/SectionsRenderer";

import { defaultSplitHeroContent } from "./SplitHeroLayout.defaults";
import { resolveLayoutContent, type LayoutProps } from "./shared";

export function SplitHeroLayout({ store, theme, content, pageSlugs }: LayoutProps) {
  const resolved = resolveLayoutContent(content, defaultSplitHeroContent(store), pageSlugs);
  return (
    <article className="space-y-16">
      <HeroSection hero={resolved.hero} theme={theme} fallbackHeading={store.name} />
      <SectionsRenderer sections={resolved.sections} theme={theme} storeSlug={store.slug} />
    </article>
  );
}
