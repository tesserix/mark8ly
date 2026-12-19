// The tab list shared by the iOS Dock and the Android NavigationBar.
import {
  LayoutDashboard,
  ShoppingBag,
  Package,
  Users,
  CircleEllipsis,
  type LucideIcon,
} from "lucide-react-native";

export const TAB_ICONS: Record<string, LucideIcon> = {
  index: LayoutDashboard,
  orders: ShoppingBag,
  products: Package,
  customers: Users,
  // CircleEllipsis, not MoreHorizontal: the bare three-dot glyph has only
  // ~9px of vertical ink in a 24pt box, so its icon-to-label gap read as
  // detached. The circle ring gives it comparable vertical mass.
  more: CircleEllipsis,
};

// Short labels — slots are equal fifths, so a long title would truncate. The
// full screen title is still used for accessibility.
export const TAB_LABELS: Record<string, string> = {
  index: "Home",
  orders: "Orders",
  products: "Products",
  customers: "Customers",
  more: "More",
};

// Minimal slice of the react-navigation tabBar props expo-router passes.
export interface TabRoute {
  key: string;
  name: string;
}
export interface TabBarProps {
  state: { index: number; routes: TabRoute[] };
  descriptors: Record<string, { options: { title?: string } }>;
  emitter: {
    emit: (event: { type: "tabPress"; target: string; canPreventDefault: true }) => { defaultPrevented: boolean };
  };
  // Takes a route KEY, not a name (expo-router 58).
  navigateToTab: (routeKey: string) => void;
}
