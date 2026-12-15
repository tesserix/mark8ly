import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";

import { Footer } from "@/components/Footer";
import type { StorefrontBranding } from "@/lib/api/marketplace-api";

const LINK = '<a href="https://mark8ly.com/shopper-privacy"';

// Sellers are the controllers of their shoppers' data; every shop links the
// platform notice that explains that, white-label shops included.
describe("storefront footer: shopper privacy link", () => {
  it("is on every shop", () => {
    const html = renderToStaticMarkup(<Footer storeName="Bondi Store" branding={null} />);
    expect(html).toContain(LINK);
    expect(html).toContain("Shopper privacy");
  });

  it("stays when the seller hides 'Powered by'", () => {
    const html = renderToStaticMarkup(
      <Footer storeName="Bondi Store" branding={{ show_powered_by: false } as StorefrontBranding} />,
    );
    expect(html).not.toContain("Powered by");
    expect(html).toContain(LINK);
  });
});
