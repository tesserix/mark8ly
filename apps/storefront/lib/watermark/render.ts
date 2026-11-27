import sharp from "sharp";
import { buildWatermarkSvg, type WatermarkPlacement, type WatermarkSize } from "@repo/ui/watermark";

export const WATERMARK_WIDTHS = [256, 640, 1080, 1600] as const;

/** Snap a requested width up to the next allowed bucket; unknown/invalid/oversize -> largest. */
export function snapWidth(w: string | null): number {
  const n = Number(w);
  if (!w || !Number.isFinite(n) || n <= 0) return 1600;
  return WATERMARK_WIDTHS.find((x) => x >= n) ?? 1600;
}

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

export async function renderWatermarked(
  src: Buffer,
  o: {
    width: number;
    placement: WatermarkPlacement;
    size: WatermarkSize;
    opacity: number;
    mark: { kind: "logo"; png: Buffer } | { kind: "text"; text: string };
  },
): Promise<{ body: Buffer; contentType: "image/png" | "image/jpeg" }> {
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
    mark:
      o.mark.kind === "logo"
        ? { kind: "logo", href: `data:image/png;base64,${o.mark.png.toString("base64")}` }
        : o.mark,
  });
  const marked = sharp(data, { raw: info }).composite([{ input: Buffer.from(svg) }]);
  return format === "png"
    ? { body: await marked.png().toBuffer(), contentType: "image/png" }
    : { body: await marked.flatten({ background: "#fff" }).jpeg({ quality: 82, mozjpeg: true }).toBuffer(), contentType: "image/jpeg" };
}
