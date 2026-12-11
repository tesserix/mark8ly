import { Platform } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";

/**
 * iOS gets the floating Dock; Android gets a Material 3 navigation bar
 * attached to the bottom edge (components/navigation/NavigationBar). The
 * metrics below describe whichever one this platform shows, so every
 * screen's scroll padding follows without knowing which.
 */
export const USES_MATERIAL_NAV = Platform.OS === "android";

/** Bar height: the floating dock, or Material 3's 80dp navigation bar. */
export const DOCK_HEIGHT = USES_MATERIAL_NAV ? 80 : 64;

/** Gap between the bar and the bottom safe-area inset (none when attached). */
export const DOCK_BOTTOM_GAP = USES_MATERIAL_NAV ? 0 : 4;

/**
 * Bottom padding a scroll view needs so its last row clears the bar
 * (bar height + gap + safe-area inset + a breathing row).
 */
export function useDockClearance(): number {
  const insets = useSafeAreaInsets();
  return insets.bottom + DOCK_BOTTOM_GAP + DOCK_HEIGHT + 12;
}
