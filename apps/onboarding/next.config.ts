import path from "node:path";
import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  output: "standalone",
  // Tell Next.js where the workspace root is so the standalone bundle
  // includes the right node_modules for monorepo builds inside Docker.
  outputFileTracingRoot: path.join(__dirname, "../.."),
  reactStrictMode: true,
  transpilePackages: ["@repo/aws-runtime"],
  // Pricing lives on the homepage; /pricing is the URL people guess and
  // paste into DMs. Temporary so a real /pricing page can replace it later.
  async redirects() {
    return [{ source: "/pricing", destination: "/#pricing", permanent: false }];
  },
  // Same baseline security headers as admin + storefront. The onboarding
  // app collects merchant-signup PII (emails, addresses, tax IDs) and is
  // framed against the marketing domain — it needs identical protections.
  async headers() {
    return [
      {
        source: "/:path*",
        headers: [
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "X-Frame-Options", value: "DENY" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
          {
            key: "Strict-Transport-Security",
            value: "max-age=31536000; includeSubDomains",
          },
          // Content-Security-Policy is issued by middleware: the
          // credential routes get a per-request nonce, which a static
          // header cannot carry. Two CSP headers would be intersected,
          // so it must not also live here.
          { key: "Permissions-Policy", value: "geolocation=(), microphone=(), camera=()" },
        ],
      },
    ];
  },
};

export default nextConfig;
