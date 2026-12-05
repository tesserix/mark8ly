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

/**
 * The slug-scoped admin host to send a signed-in user to from a canonical
 * admin host, keeping its environment: admin.dev.mark8ly.com →
 * {slug}-admin.dev.mark8ly.com, admin-uat.mark8ly.com → {slug}-admin-uat.mark8ly.com.
 */
export function slugAdminHost(host: string, slug: string): string {
  const own = splitMark8lyHost(host);
  const parts = host.split(".");
  const first = own?.labels[0] ?? parts[0] ?? "";
  const base = own?.base ?? parts.slice(-2).join(".");
  const adminPrefix = first === "admin-uat" ? "admin-uat" : "admin";
  return `${slug}-${adminPrefix}.${base}`;
}
