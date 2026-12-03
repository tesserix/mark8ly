import { describe, expect, it } from "vitest";
import { buildCsp, buildStaticCsp } from "./csp";

function scriptSrc(csp: string): string {
  return csp.split("; ").find((d) => d.startsWith("script-src ")) ?? "";
}

describe("onboarding CSP", () => {
  // Cloudflare injects the beacon at the edge without our nonce, and neither
  // policy uses 'strict-dynamic', so the host entry is what lets it run.
  it.each([
    ["nonce policy", buildCsp("n", "sha256-x", "production")],
    ["static policy", buildStaticCsp("production")],
  ])("%s allows the Cloudflare Web Analytics beacon", (_, csp) => {
    const directive = scriptSrc(csp);
    expect(directive).toContain("https://static.cloudflareinsights.com");
    expect(directive).not.toContain("'strict-dynamic'");
  });
});
