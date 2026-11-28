// Dependency-free so the client-side image loader can import it without pulling in sharp.
export const WATERMARK_WIDTHS = [256, 640, 1080, 1600] as const;

/** Snap a requested width up to the next allowed bucket; unknown/invalid/oversize -> largest. */
export function snapWidth(w: string | null): number {
  const n = Number(w);
  if (!w || !Number.isFinite(n) || n <= 0) return 1600;
  return WATERMARK_WIDTHS.find((x) => x >= n) ?? 1600;
}
