import { ArrowLeft, ChevronLeft } from "lucide-react-native";
import { theme } from "@/lib/theme";
import { IS_MATERIAL } from "@/lib/material";

/**
 * The "go back" glyph for a header's leading button: Material 3's 24dp
 * arrow on Android, the iOS chevron (unchanged) everywhere else.
 */
export function BackGlyph() {
  return IS_MATERIAL ? (
    <ArrowLeft size={24} color={theme.colors.text} strokeWidth={2} />
  ) : (
    <ChevronLeft size={22} color={theme.colors.text} strokeWidth={1.75} />
  );
}
