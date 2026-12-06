// Base domains mark8ly serves itself, longest first so dev.mark8ly.com
// (the AWS development stage) wins over mark8ly.com.
export const MARK8LY_BASES = ["dev.mark8ly.com", "mark8ly.com", "mark8ly.dev", "lvh.me"] as const;

/**
 * Splits a lower-cased host (no port) into the mark8ly base it sits under
 * and the labels left of it ([] for the apex). Null for any other host.
 */
export function splitMark8lyHost(host: string): { base: string; labels: string[] } | null {
  for (const base of MARK8LY_BASES) {
    if (host === base) return { base, labels: [] };
    if (host.endsWith("." + base)) return { base, labels: host.slice(0, -base.length - 1).split(".") };
  }
  return null;
}
