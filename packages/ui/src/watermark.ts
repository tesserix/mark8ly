// Shared by the storefront sharp renderer and the admin live preview (which
// injects the result as HTML), so every interpolated string goes through esc().

export type WatermarkPlacement =
  | "top-left"
  | "top-right"
  | "bottom-left"
  | "bottom-right"
  | "centre"
  | "repeated";
export type WatermarkSize = "small" | "medium" | "large";
export const WATERMARK_SIZE_FRACTION: Record<WatermarkSize, number> = {
  small: 0.12,
  medium: 0.2,
  large: 0.3,
};
export type WatermarkMarkInput =
  | { kind: "logo"; href: string }
  | { kind: "text"; text: string };

const PLACEMENTS: readonly WatermarkPlacement[] = [
  "top-left",
  "top-right",
  "bottom-left",
  "bottom-right",
  "centre",
  "repeated",
];

const ESC: Record<string, string> = {
  "&": "&amp;",
  "<": "&lt;",
  ">": "&gt;",
  '"': "&quot;",
  "'": "&apos;",
};
const esc = (s: string) => s.replace(/[&<>"']/g, (c) => ESC[c] ?? c);
const r = Math.round;

export function buildWatermarkSvg(i: {
  width: number;
  height: number;
  placement: WatermarkPlacement;
  size: WatermarkSize;
  opacity: number;
  mark: WatermarkMarkInput;
}): string {
  const { mark } = i;
  // Output is injected as HTML in admin: coerce numbers, never print raw input.
  const dim = (v: unknown) => {
    const n = r(Number(v));
    return Number.isFinite(n) ? Math.max(1, n) : 1;
  };
  const w = dim(i.width);
  const h = dim(i.height);
  const opacity = Math.min(60, Math.max(10, (Number.isFinite(r(Number(i.opacity))) ? r(Number(i.opacity)) : 10)));
  const placement: WatermarkPlacement = PLACEMENTS.includes(i.placement) ? i.placement : "bottom-right";
  const size: WatermarkSize = Object.hasOwn(WATERMARK_SIZE_FRACTION, i.size) ? i.size : "medium";
  const s = Math.min(w, h);
  const box = r(s * WATERMARK_SIZE_FRACTION[size]);
  const margin = r(s * 0.04);

  const chars = mark.kind === "text" ? [...mark.text].length : 0;
  // Floored to 0.1 so rounding can never push the text past the 80% width cap.
  const fontSize =
    Math.floor(Math.min(box * 0.5, (w * 0.8) / (Math.max(1, chars) * 0.6)) * 10) / 10;

  const renderMark = (
    cw: number,
    ch: number,
    p: Exclude<WatermarkPlacement, "repeated"> | "tile",
  ): string => {
    const left = p === "top-left" || p === "bottom-left";
    const right = p === "top-right" || p === "bottom-right";
    const top = p === "top-left" || p === "top-right";
    const bottom = p === "bottom-left" || p === "bottom-right";
    if (mark.kind === "logo") {
      const x = left ? margin : right ? cw - margin - box : r((cw - box) / 2);
      const y = top ? margin : bottom ? ch - margin - box : r((ch - box) / 2);
      const par = `x${left ? "Min" : right ? "Max" : "Mid"}Y${top ? "Min" : bottom ? "Max" : "Mid"}`;
      return `<image href="${esc(mark.href)}" x="${x}" y="${y}" width="${box}" height="${box}" preserveAspectRatio="${par} meet"/>`;
    }
    const x = left ? margin : right ? cw - margin : r(cw / 2);
    const anchor = left ? "start" : right ? "end" : "middle";
    const y = top
      ? r(margin + fontSize * 0.8)
      : bottom
        ? r(ch - margin - fontSize * 0.2)
        : r(ch / 2 + fontSize * 0.35);
    const sw = Math.round(fontSize * 0.05 * 100) / 100;
    return `<text x="${x}" y="${y}" text-anchor="${anchor}" font-family="Noto Sans" font-weight="600" font-size="${fontSize}" fill="#fff" stroke="#000" stroke-opacity="0.5" stroke-width="${sw}" paint-order="stroke">${esc(mark.text)}</text>`;
  };

  let body: string;
  if (placement === "repeated") {
    const textW = chars * fontSize * 0.6;
    const tw = r(Math.max(box * 2.2, textW + box * 0.6));
    const th = r(box * 1.6);
    body =
      `<defs><pattern id="wm" patternUnits="userSpaceOnUse" width="${tw}" height="${th}" patternTransform="rotate(-30)">` +
      renderMark(tw, th, "tile") +
      `</pattern></defs><rect width="100%" height="100%" fill="url(#wm)"/>`;
  } else {
    body = renderMark(w, h, placement);
  }

  return `<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}" viewBox="0 0 ${w} ${h}"><g opacity="${opacity / 100}">${body}</g></svg>`;
}

// Shared so the storefront's logo fetch (SSRF guard) and the admin preview
// (which injects the href as HTML) accept exactly the same urls.
const LOGO_HOSTS = ["storage.googleapis.com", "cdn.mark8ly.com"];
const DEV_LOGO_HOSTS = ["localhost", "fake-gcs-server"];

// The caller decides `allowDevHosts` (process.env.NODE_ENV !== "production") so
// this shared package reads no env of its own.
export function isAllowedLogoUrl(u: string, allowDevHosts = false): boolean {
  let url: URL;
  try {
    url = new URL(u);
  } catch {
    return false;
  }
  if (url.username || url.password) return false;
  const h = url.hostname;
  if (url.protocol === "https:" && !url.port && (LOGO_HOSTS.includes(h) || h.endsWith(".storage.googleapis.com"))) return true;
  return (
    allowDevHosts &&
    (url.protocol === "http:" || url.protocol === "https:") &&
    DEV_LOGO_HOSTS.includes(h)
  );
}
