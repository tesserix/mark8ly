import type { Metadata } from "next";
import { BrandBar } from "@repo/ui/brand-bar";

import { ResetPasswordForm } from "@/components/auth/ResetPasswordForm";

export const metadata: Metadata = {
  title: "Reset password",
  robots: { index: false, follow: false },
};

interface ResetPasswordPageProps {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}

/**
 * /reset-password — code-entry page /forgot-password sends merchants to
 * after Cognito emails them a reset code.
 */
export default async function ResetPasswordPage({
  searchParams,
}: ResetPasswordPageProps) {
  const params = await searchParams;
  // /forgot-password passes the address it sent the code to.
  const email = typeof params.email === "string" ? params.email : "";

  return (
    <>
      <BrandBar homeHref={process.env.NEXT_PUBLIC_MARKETING_URL || "https://mark8ly.com"} />
      <main id="main" className="px-6 py-16 sm:py-24">
        <div className="mx-auto w-full max-w-md">
          <ResetPasswordForm email={email} />
        </div>
      </main>
    </>
  );
}
