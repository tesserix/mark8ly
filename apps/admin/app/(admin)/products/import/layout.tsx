import type { ReactNode } from "react";

import { noAccess } from "@/components/layout/NoAccess";

// The import pages are client components, so the role guard lives here.
export default async function ProductImportLayout({ children }: { children: ReactNode }) {
  const denied = await noAccess("/products/import");
  if (denied) return denied;
  return children;
}
