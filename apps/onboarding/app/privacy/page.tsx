import { MarketingPage } from "@/components/marketing/primitives";
import { PrivacyContent } from "@/components/legal/privacy-content";

export const metadata = {
  title: "Privacy",
  description:
    "Plain-language privacy policy for Mark8ly. Tesserix Pty Ltd, New South Wales, Australia. APP-compliant, GDPR and UK GDPR honoured, CCPA/CPRA rights, DPDP aligned. We don&rsquo;t sell or share personal information for cross-context behavioural advertising.",
  alternates: { canonical: "/privacy" },
};

export default function PrivacyPolicyPage() {
  return (
    <MarketingPage>
      <PrivacyContent />
    </MarketingPage>
  );
}
