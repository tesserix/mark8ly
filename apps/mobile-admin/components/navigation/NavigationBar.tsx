// NavigationBar — the Android tab bar, following Material 3's navigation bar:
// attached full-width to the bottom edge on the elevated surface, 80dp tall,
// an icon with a pill-shaped active indicator behind it and a label beneath,
// and a ripple on press. iOS keeps the floating Dock (./Dock); the two share
// the tab list, labels and press behaviour so they cannot drift.
//
// Unlike the floating Dock it is NOT absolutely positioned: bottom-tabs lays it
// out below the screen, so tab screens (and their scroll indicators) end at
// its top edge. useDockClearance() knows this (dock-metrics).

import { Pressable, StyleSheet, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { LayoutDashboard } from "lucide-react-native";
import { adminHaptics } from "@repo/mobile-shared/haptics/feedback";
import { Text } from "@/components/ui/Text";
import { theme } from "@/lib/theme";
import { DOCK_HEIGHT } from "./dock-metrics";
import { TAB_ICONS, TAB_LABELS, type TabBarProps } from "./tab-items";

const ICON_SIZE = 24;
// Material 3: 64 x 32 active indicator, full pill.
const INDICATOR_WIDTH = 64;
const INDICATOR_HEIGHT = 32;
const LABEL_MAX_FONT_SCALE = 1.4;

export function NavigationBar({ state, descriptors, emitter, navigateToTab }: TabBarProps) {
  const insets = useSafeAreaInsets();

  return (
    <View
      style={[styles.root, { paddingBottom: insets.bottom }]}
      accessibilityRole="tablist"
      testID="material-navigation-bar"
    >
      {state.routes.map((route, index) => {
        const { options } = descriptors[route.key] ?? { options: {} };
        const label = options?.title ?? route.name;
        const tabLabel = TAB_LABELS[route.name] ?? label;
        const isActive = state.index === index;
        const Icon = TAB_ICONS[route.name] ?? LayoutDashboard;

        const onPress = () => {
          const event = emitter.emit({ type: "tabPress", target: route.key, canPreventDefault: true });
          if (event.defaultPrevented) return;
          if (!isActive) void adminHaptics.selectionChanged();
          // Same as the Dock: navigating to the focused tab pops its stack,
          // and never leaves an active tab as a dead button.
          navigateToTab(route.key);
        };

        return (
          <Pressable
            key={route.key}
            onPress={onPress}
            accessibilityRole="tab"
            accessibilityState={{ selected: isActive }}
            accessibilityLabel={label}
            style={styles.slot}
          >
            <View
              style={[styles.indicator, isActive && styles.indicatorActive]}
              testID={isActive ? "nav-indicator-active" : undefined}
            >
              {/* Ripple on the indicator, as Material 3 does, so the press
                  reads on the icon rather than across the whole slot. */}
              <Pressable
                onPress={onPress}
                android_ripple={{ ...theme.press.rippleInk, borderless: false }}
                style={styles.indicatorPress}
                accessible={false}
                importantForAccessibility="no"
              >
                <Icon
                  size={ICON_SIZE}
                  color={isActive ? theme.colors.text : theme.colors.textTertiary}
                  strokeWidth={isActive ? 2.4 : 1.8}
                />
              </Pressable>
            </View>
            <Text
              preset="caption"
              className={isActive ? "font-sans-semibold" : "font-sans"}
              style={[styles.label, { color: isActive ? theme.colors.text : theme.colors.textTertiary }]}
              numberOfLines={1}
              maxFontSizeMultiplier={LABEL_MAX_FONT_SCALE}
            >
              {tabLabel}
            </Text>
          </Pressable>
        );
      })}
    </View>
  );
}

const styles = StyleSheet.create({
  root: {
    flexDirection: "row",
    backgroundColor: theme.colors.elevated,
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: theme.colors.border,
    elevation: 3,
  },
  slot: {
    flex: 1,
    height: DOCK_HEIGHT,
    alignItems: "center",
    justifyContent: "center",
    gap: 4,
  },
  indicator: {
    width: INDICATOR_WIDTH,
    height: INDICATOR_HEIGHT,
    borderRadius: INDICATOR_HEIGHT / 2,
    overflow: "hidden",
  },
  indicatorActive: {
    backgroundColor: theme.colors.accentTint,
  },
  indicatorPress: {
    flex: 1,
    alignItems: "center",
    justifyContent: "center",
  },
  // Material 3 label medium is 12sp.
  label: {
    fontSize: 12,
    lineHeight: 16,
  },
});
