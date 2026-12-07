import type { Metadata } from "next";
import { BrandBar } from "@repo/ui/brand-bar";

import { SignInForm } from "@/components/auth/SignInForm";
import { sanitizeReturnUrl } from "@/lib/auth/sanitize-return-url";

export const metadata: Metadata = { title: "Sign in" };

interface PageProps {
  searchParams: Promise<{
    returnUrl?: string;
    error?: string;
    // Set only by app/auth/google/callback/route.ts when a Google sign-in
    // reached a step-up: "email_otp" or "mfa". Both resume from the
    // pending cookie alone, so nothing secret rides in the URL.
    challenge?: string;
    // "1" when the resolved account belongs to more than one store, so
    // the post-code redirect goes to /pick-tenant instead of /dashboard.
    // A display hint only — /pick-tenant re-resolves memberships itself.
    multi?: string;
  }>;
}

/**
 * Admin /login — returning-user funnel.
 *
 * Hosted at the canonical `admin.mark8ly.com` host. Two paths to a
 * session:
 *   1. Email + password — the `signInWithPassword` server action
 *      (marketplace-api /auth/login, Cognito).
 *   2. Continue with Google — a full-page bounce to Google, landing back
 *      at /auth/google/callback.
 *
 * The `returnUrl` query param is set by middleware on per-tenant
 * subdomains that bounce here for authentication. After sign-in the
 * form redirects back to that URL — the session cookie is scoped to
 * .mark8ly.com so it carries across the bounce.
 */
export default async function LoginPage({ searchParams }: PageProps) {
  const { returnUrl, error, challenge, multi } = await searchParams;
  const safeReturnUrl = sanitizeReturnUrl(returnUrl);

  return (
    <>
      <BrandBar homeHref={process.env.NEXT_PUBLIC_MARKETING_URL || "https://mark8ly.com"} />
      <main id="main" className="px-6 py-16 sm:py-24">
        <div className="mx-auto w-full max-w-md">
          <SignInForm
            returnUrl={safeReturnUrl}
            googleErrorCode={error || undefined}
            initialChallenge={
              challenge === "email_otp" || challenge === "mfa" ? challenge : undefined
            }
            initialMultipleTenants={multi === "1"}
          />
          {/* Operator disclosure on the sign-in screen: this is where a
              merchant decides to trust the platform, and the entity on their
              settlement statement should not be a surprise later. */}
          <p className="mt-10 text-center text-xs leading-relaxed text-muted-foreground">
            Tesserix Pty Ltd
            <br />
            ACN 694 070 865 · ABN 59 694 070 865
          </p>
        </div>
      </main>
    </>
  );
}
