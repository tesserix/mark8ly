import { HeroSection } from "@/components/homepage/HeroSection";
import { SectionsRenderer } from "@/components/homepage/SectionsRenderer";

import { defaultCatalogFirstContent } from "./CatalogFirstLayout.defaults";
import { resolveLayoutContent, type LayoutProps } from "./shared";

export function CatalogFirstLayout({ store, theme, content, pageSlugs }: LayoutProps) {
  const resolved = resolveLayoutContent(content, defaultCatalogFirstContent(store), pageSlugs);
  return (
    <article className="space-y-12">
      <HeroSection hero={resolved.hero} theme={theme} fallbackHeading={store.name} />
      <SectionsRenderer sections={resolved.sections} theme={theme} storeSlug={store.slug} />
    </article>
  );
}
