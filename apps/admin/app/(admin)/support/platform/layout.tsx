import type { ReactNode } from "react";
import { notFound } from "next/navigation";

import { publicConfig } from "@/lib/config";

export default function PlatformSupportLayout({ children }: { children: ReactNode }) {
  if (!publicConfig.platformSupportEnabled) notFound();
  return children;
}
