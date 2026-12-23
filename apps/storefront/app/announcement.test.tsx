import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { PromotionBar } from "@/components/PromotionBar";

describe("announcement alignment", () => {
  it.each([undefined, "left", "center", "right"] as const)("renders %s with and without a link", (alignment) => {
    for (const link of [undefined, "/products"]) {
      const html = renderToStaticMarkup(
        <PromotionBar announcement={{ active: true, text: "Open", link, alignment }} />,
      );
      expect(html).toContain("text-" + (alignment ?? "left"));
      expect(html.includes('href="/products"')).toBe(Boolean(link));
    }
  });
  it("keeps disabled announcements hidden", () => {
    const html = renderToStaticMarkup(
      <PromotionBar announcement={{ active: false, text: "Hidden", alignment: "right" }} />,
    );
    expect(html).toBe("");
  });
});
