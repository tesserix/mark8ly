import { Link2, Code, Image, Home, Palette, FileText, Search, Scroll, Stamp } from "lucide-react";

export const brandingTabs = [
  { key: "identity", label: "Identity", icon: Image },
  { key: "theme", label: "Theme", icon: Palette },
  { key: "homepage", label: "Homepage", icon: Home },
  { key: "pages", label: "Pages", icon: FileText },
  { key: "footer", label: "Footer", icon: Link2 },
  { key: "seo", label: "SEO", icon: Search },
  { key: "policies", label: "Policies", icon: Scroll },
  { key: "watermark", label: "Watermark", icon: Stamp },
  { key: "advanced", label: "Advanced", icon: Code },
] as const;
