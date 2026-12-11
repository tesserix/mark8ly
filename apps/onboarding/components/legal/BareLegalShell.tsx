"use client";

import { useEffect, useRef, type ReactNode } from "react";

/**
 * The legal pages as the merchant app opens them: no site header, footer or
 * cross-links. App Review treats a path from the app to pricing or sign-up as
 * a call to buy outside the app (guideline 3.1.3(f)), and the site chrome and
 * the links between policy pages all lead there. Links inside the text are
 * turned into plain text; mail links stay.
 */
export function BareLegalShell({ children }: { children: ReactNode }) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    ref.current?.querySelectorAll("a[href]").forEach((a) => {
      const href = a.getAttribute("href") ?? "";
      if (href.startsWith("mailto:")) return;
      a.removeAttribute("href");
      a.setAttribute("role", "text");
    });
  }, []);
  return (
    <div ref={ref} className="bg-background text-foreground">
      <main id="main" className="pb-16">
        {children}
      </main>
    </div>
  );
}
