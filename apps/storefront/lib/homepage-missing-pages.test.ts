import { describe, expect, it } from "vitest";
import { resolveLayoutContent } from "@/components/layouts/shared";

const recipe = {
  hero: { heading: "aus store", cta_label: "Shop", cta_url: "/products", cta_secondary_label: "Read the story", cta_secondary_url: "/pages/about" },
  sections: [{ type: "letter" as const, title: "Hi", body: "x", cta_label: "About the studio", cta_url: "/pages/about" }],
};

describe("default homepage buttons to store pages", () => {
  it("drops buttons to a page the store has not published", () => {
    const r = resolveLayoutContent(null, recipe as never, ["returns"]);
    expect(r.hero?.cta_url).toBe("/products");
    expect(r.hero?.cta_secondary_url).toBeNull();
    expect(r.hero?.cta_secondary_label).toBeNull();
    expect((r.sections[0] as { cta_url?: string | null }).cta_url).toBeNull();
  });

  it("keeps them once the page exists, and leaves authored content alone", () => {
    expect(resolveLayoutContent(null, recipe as never, ["about"]).hero?.cta_secondary_url).toBe("/pages/about");
    const authored = { hero: recipe.hero, sections: recipe.sections };
    expect(resolveLayoutContent(authored as never, recipe as never, []).hero?.cta_secondary_url).toBe("/pages/about");
  });
});
