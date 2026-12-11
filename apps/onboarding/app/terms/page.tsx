import { MarketingPage } from "@/components/marketing/primitives";
import { TermsContent } from "@/components/legal/terms-content";

export const metadata = {
  title: "Terms",
  description:
    "Mark8ly Terms of Service. Ninety-day free trial, then one of three clear plans from $15 a month billed yearly. No transaction fees from Mark8ly. Governed by New South Wales, Australia. Australian Consumer Law always applies.",
  alternates: { canonical: "/terms" },
};

export default function TermsOfServicePage() {
  return (
    <MarketingPage>
      <TermsContent />
    </MarketingPage>
  );
}
