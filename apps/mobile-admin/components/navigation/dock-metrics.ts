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
 * Whether the bar floats OVER the screen. iOS's Dock does; Android's Material
 * bar sits in the layout below the screen (NavigationBar is not absolutely
 * positioned), so a tab screen ends at the bar's top edge. That matters for
 * Android's native scroll indicator: it runs the full height of its scroll
 * view, so a list that extended behind an opaque bar had the bottom of its
 * thumb hidden there and looked stuck.
 */
export const NAV_OVERLAYS_CONTENT = !USES_MATERIAL_NAV;

/** Room left between a tab screen's content and the bar. */
const CLEARANCE_GAP = 12;

/**
 * Bottom padding a scroll view needs so its last row clears the bar: on iOS
 * the dock's whole footprint (height + gap + safe-area inset) plus a
 * breathing row; on Android just the breathing row, as the bar is outside it.
 */
export function useDockClearance(): number {
  const insets = useSafeAreaInsets();
  if (!NAV_OVERLAYS_CONTENT) return CLEARANCE_GAP;
  return insets.bottom + DOCK_BOTTOM_GAP + DOCK_HEIGHT + CLEARANCE_GAP;
}
