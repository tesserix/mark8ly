import { BareLegalShell } from "@/components/legal/BareLegalShell";
import { TermsContent } from "@/components/legal/terms-content";

export const metadata = {
  title: "Terms",
  // The canonical copy is /terms; this bare one exists only for the app.
  alternates: { canonical: "/terms" },
  robots: { index: false, follow: false },
};

export default function AppLegalTermsPage() {
  return (
    <BareLegalShell>
      <TermsContent />
    </BareLegalShell>
  );
}
