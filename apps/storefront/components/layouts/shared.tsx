import type {
  HomepageContent,
  HomepageHero,
  HomepageSection,
} from "@/lib/api/marketplace-api";
import type { PublicStore } from "@/lib/api/platform-api";
import type { StorefrontTheme } from "@repo/ui/storefront-theme";

export interface LayoutProps {
  store: PublicStore;
  theme: StorefrontTheme;
  content?: HomepageContent | null;
  /** Published page slugs; default buttons to a missing page are dropped. */
  pageSlugs?: string[];
}

export interface ResolvedLayoutContent {
  hero: HomepageHero | null;
  sections: HomepageSection[];
}

/** Resolves the hero + sections a layout should render.
 *
 *  Rules:
 *  - If the merchant authored any sections, use their sections verbatim
 *    AND their hero (or null if they opted out). The recipe does not
 *    fill gaps — authored content is all-or-nothing to avoid a
 *    merchant-authored page with surprise recipe content appearing.
 *  - If the merchant authored no sections, the recipe provides both
 *    hero and sections. An authored hero still wins over the recipe
 *    hero in this case so hero-only edits persist.
 */
export function resolveLayoutContent(
  content: HomepageContent | null | undefined,
  recipe: { hero?: HomepageHero; sections: HomepageSection[] },
  pageSlugs?: string[],
): ResolvedLayoutContent {
  const authoredSections = content?.sections ?? [];
  const hasAuthored = authoredSections.length > 0;
  const recipeHero = recipe.hero ? withoutMissingPages(recipe.hero, pageSlugs) : null;
  return {
    hero: content?.hero ?? (hasAuthored ? null : recipeHero),
    sections: hasAuthored ? authoredSections : recipe.sections.map((s) => withoutMissingPages(s, pageSlugs)),
  };
}

// The built-in recipes link to /pages/about; a store without that page would
// show a button to a 404. Merchant-authored content is left as written.
function missingPage(url: string | null | undefined, pageSlugs: string[] | undefined): boolean {
  const slug = url?.match(/^\/pages\/([^/?#]+)/)?.[1];
  return Boolean(slug && pageSlugs && !pageSlugs.includes(slug));
}

export function withoutMissingPages<T extends object>(block: T, pageSlugs: string[] | undefined): T {
  const b = block as T & { cta_url?: string | null; cta_label?: string | null; cta_secondary_url?: string | null; cta_secondary_label?: string | null };
  const out = { ...b };
  if (missingPage(b.cta_url, pageSlugs)) { out.cta_url = null; out.cta_label = null; }
  if (missingPage(b.cta_secondary_url, pageSlugs)) { out.cta_secondary_url = null; out.cta_secondary_label = null; }
  return out;
}
