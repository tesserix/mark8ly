import sharp from "sharp";
import {
  buildWatermarkSvg,
  type WatermarkColor,
  type WatermarkDirection,
  type WatermarkPlacement,
  type WatermarkSize,
} from "@repo/ui/watermark";

// Scripts the bundled Noto fonts cover.
const SUPPORTED = /^[\p{Script=Latin}\p{Script=Devanagari}\p{Script=Bengali}\p{Script=Tamil}\p{Script=Telugu}\p{Script=Kannada}\p{Script=Malayalam}\p{Script=Gujarati}\p{Script=Gurmukhi}\p{Script=Thai}\p{Script=Common}\p{Script=Inherited}]*$/u;

export function pickMarkText(storeName: string, storeSlug: string): string {
  return storeName.trim() && SUPPORTED.test(storeName) ? storeName : storeSlug;
}

// Fail closed on SVG features that can load external data (entities, doctype, non-data/fragment refs).
function assertSafeLogo(bytes: Buffer) {
  // gzip (svgz) and oversize input would hide content from the text scan below.
  if (bytes.length > 2_000_000 || (bytes[0] === 0x1f && bytes[1] === 0x8b)) throw new Error("unsafe logo svg");
  const t = bytes.toString("utf8");
  if (!/<svg[\s>]/i.test(t)) return;
  if (/<!(ENTITY|DOCTYPE)/i.test(t)) throw new Error("unsafe logo svg");
  for (const m of t.matchAll(/href\s*=\s*(["'])(.*?)\1/gis)) {
    const v = m[2]!.trim();
    if (!v.startsWith("#") && !/^data:/i.test(v)) throw new Error("unsafe logo svg");
  }
}

export async function prepareLogo(bytes: Buffer): Promise<Buffer> {
  assertSafeLogo(bytes);
  return sharp(bytes, { limitInputPixels: 16_000_000 }).resize(512, 512, { fit: "inside" }).png().toBuffer();
}

/** Largest PNG body sent as PNG: 6 MB response limit, base64 (x4/3), headroom for headers. */
export const MAX_PNG_BYTES = 3_500_000;

export async function renderWatermarked(
  src: Buffer,
  o: {
    width: number;
    placement: WatermarkPlacement;
    size: WatermarkSize;
    opacity: number;
    color?: WatermarkColor;
    direction?: WatermarkDirection;
    mark: { kind: "logo"; png: Buffer } | { kind: "text"; text: string };
  },
): Promise<{ body: Buffer; contentType: "image/png" | "image/jpeg" | "image/webp" }> {
  // No try/catch: any sharp error must propagate so the route fails closed.
  const input = () => sharp(src, { limitInputPixels: 50_000_000 });
  const { format } = await input().metadata();
  const { data, info } = await input()
    .rotate()
    .resize({ width: o.width, height: o.width, fit: "inside", withoutEnlargement: true })
    .raw() // raw intermediate: avoids a second lossy JPEG encode
    .toBuffer({ resolveWithObject: true });

  const svg = buildWatermarkSvg({
    width: info.width,
    height: info.height,
    placement: o.placement,
    size: o.size,
    opacity: o.opacity,
    color: o.color,
    direction: o.direction,
    mark:
      o.mark.kind === "logo"
        ? { kind: "logo", href: `data:image/png;base64,${o.mark.png.toString("base64")}` }
        : o.mark,
  });
  const marked = sharp(data, { raw: info }).composite([{ input: Buffer.from(svg) }]);
  if (format !== "png") {
    return { body: await marked.flatten({ background: "#fff" }).jpeg({ quality: 82, mozjpeg: true }).toBuffer(), contentType: "image/jpeg" };
  }
  const png = await marked.png({ compressionLevel: 9 }).toBuffer();
  // A photo saved as PNG can encode to several MB at 1600 px. Lambda caps a response at 6 MB
  // after base64, so anything near that goes out as WebP, which keeps transparency.
  if (png.byteLength <= MAX_PNG_BYTES) return { body: png, contentType: "image/png" };
  // Step quality down until it fits; the last step is returned whatever its size.
  let webp = png;
  for (const quality of [85, 70, 50]) {
    webp = await marked.clone().webp({ quality, alphaQuality: 90 }).toBuffer();
    if (webp.byteLength <= MAX_PNG_BYTES) break;
  }
  return { body: webp, contentType: "image/webp" };
}
