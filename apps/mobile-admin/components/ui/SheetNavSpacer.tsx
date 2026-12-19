import { View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { IS_MATERIAL } from "@/lib/material";

function NavBarSpacer() {
  const { bottom } = useSafeAreaInsets();
  return bottom > 0 ? <View testID="sheet-nav-spacer" style={{ height: bottom }} /> : null;
}

/**
 * Last child of a bottom sheet's body. Android draws the app edge-to-edge,
 * so a sheet runs down behind the system navigation bar; this reserves that
 * bar's height so a sheet's last button scrolls to rest above it rather than
 * under the back/home controls. On iOS it is nothing at all (not even a
 * safe-area read), so every sheet keeps exactly the bottom padding it had.
 */
export const SheetNavSpacer: () => React.JSX.Element | null = IS_MATERIAL
  ? NavBarSpacer
  : () => null;
