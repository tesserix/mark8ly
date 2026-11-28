import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";

import { ProductImage } from "@/components/ProductImage";
import nextConfig from "../next.config";
import { isMediaRoute, mediaLoader } from "./media-image";

const MEDIA = "/media/p/11111111-1111-4111-8111-111111111111/0123456789ab";

describe("next.config images", () => {
  // Next 16 404s every /_next/image request unless images.loader is "default".
  it("keeps the default optimiser loader", () => {
    expect(nextConfig.images?.loader ?? "default").toBe("default");
    expect(nextConfig.images?.loaderFile).toBeUndefined();
  });
});

describe("mediaLoader", () => {
  it.each([
    [100, 256],
    [640, 640],
    [750, 1080],
    [3840, 1600],
  ])("w=%s -> snapped %s", (width, want) => {
    expect(mediaLoader({ src: MEDIA, width })).toBe(`${MEDIA}?w=${want}`);
  });
  it("only claims route addresses", () => {
    expect(isMediaRoute(MEDIA)).toBe(true);
    expect(isMediaRoute("https://storage.googleapis.com/b/k.jpg")).toBe(false);
    expect(isMediaRoute({ src: MEDIA })).toBe(false);
  });
});

describe("ProductImage", () => {
  const attrs = (html: string) => ({
    src: html.match(/ src="([^"]*)"/)?.[1] ?? "",
    srcSet: (html.match(/ srcSet="([^"]*)"/)?.[1] ?? "").replaceAll("&amp;", "&"),
  });

  it("serves /media/ srcs straight from the route at snapped widths", () => {
    const { src, srcSet } = attrs(renderToStaticMarkup(<ProductImage src={MEDIA} alt="" fill sizes="50vw" />));
    expect(src.startsWith(`${MEDIA}?w=`)).toBe(true);
    const entries = srcSet.split(", ");
    expect(entries.length).toBeGreaterThan(0);
    for (const e of entries) expect(e).toMatch(new RegExp(`^${MEDIA}\\?w=(256|640|1080|1600) \\d+w$`));
  });

  it("keeps bucket srcs on the optimiser", () => {
    const { src, srcSet } = attrs(
      renderToStaticMarkup(<ProductImage src="https://storage.googleapis.com/b/k.jpg" alt="" fill sizes="50vw" />),
    );
    expect(src.startsWith("/_next/image?url=https%3A%2F%2Fstorage.googleapis.com")).toBe(true);
    for (const e of srcSet.split(", ")) expect(e.startsWith("/_next/image?url=")).toBe(true);
  });
});
