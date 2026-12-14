import type { CustomDomain } from "@/lib/api/settings-tier2-api";
import { adminBaseDomain } from "@/lib/auth/sign-in-href";

/**
 * The address customers reach the shop at: its active custom domain, else
 * {slug} under the base domain this admin runs on (dev.mark8ly.com on dev).
 */
export function shopAddress(slug: string, adminHost: string, domains: CustomDomain[]): string {
  const custom = domains.find((d) => d.status === "active");
  if (custom) return custom.domain;
  return `${slug}.${adminBaseDomain(adminHost.split(":")[0]!.toLowerCase())}`;
}
