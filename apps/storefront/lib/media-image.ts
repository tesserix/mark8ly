import { snapWidth } from "./watermark/widths";

// Watermark route addresses bypass /_next/image: the optimiser fetches local srcs with no
// headers, so /media/* could not resolve host -> store behind it. Everything else keeps the optimiser.
export const isMediaRoute = (src: unknown): src is string => typeof src === "string" && src.startsWith("/media/");

export function mediaLoader({ src, width }: { src: string; width: number }): string {
  return `${src}?w=${snapWidth(String(width))}`;
}
