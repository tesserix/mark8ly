import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { buildProductJsonLd } from "./seo";

const product = (urls: string[]) =>
  ({
    title: "T",
    handle: "t",
    description: null,
    seo_description: null,
    media: urls.map((url) => ({ url, media_type: "image" })),
    price_range: { min: 1, max: 1, currency_code: "AUD" },
    variants: [{ in_stock: true }],
    categories: [],
  }) as never;

describe("buildProductJsonLd images", () => {
  let saved: string | undefined;
  beforeEach(() => {
    saved = process.env.STOREFRONT_BASE_DOMAIN;
    delete process.env.STOREFRONT_BASE_DOMAIN;
  });
  afterEach(() => {
    if (saved !== undefined) process.env.STOREFRONT_BASE_DOMAIN = saved;
  });

  it("absolutises route urls at the canonical width and leaves absolute ones alone", () => {
    const ld = buildProductJsonLd(
      { slug: "sugarcoat" } as never,
      product(["/media/p/abc/0123456789ab", "https://storage.googleapis.com/b/k.jpg"]),
    );
    expect(ld.image).toEqual([
      "https://sugarcoat.mark8ly.com/media/p/abc/0123456789ab?w=1600",
      "https://storage.googleapis.com/b/k.jpg",
    ]);
  });
});
