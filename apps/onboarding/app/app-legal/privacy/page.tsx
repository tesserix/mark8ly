import { BareLegalShell } from "@/components/legal/BareLegalShell";
import { PrivacyContent } from "@/components/legal/privacy-content";

export const metadata = {
  title: "Privacy",
  // The canonical copy is /privacy; this bare one exists only for the app.
  alternates: { canonical: "/privacy" },
  robots: { index: false, follow: false },
};

export default function AppLegalPrivacyPage() {
  return (
    <BareLegalShell>
      <PrivacyContent />
    </BareLegalShell>
  );
}
