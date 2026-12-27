import type { ReactNode } from "react";
import { View, StyleSheet, type ViewStyle } from "react-native";
import { theme } from "@/lib/theme";
import { IS_MATERIAL, controlShape, m3Colors } from "@/lib/material";

interface CardProps {
  children: ReactNode;
  style?: ViewStyle;
  /** "outline" = hairline border, "ghost" = borderless on Paper. */
  variant?: "outline" | "ghost";
  padding?: keyof typeof theme.spacing | 0;
}

export function Card({
  children,
  style,
  variant = "outline",
  padding = "lg",
}: CardProps) {
  const padValue = padding === 0 ? 0 : theme.spacing[padding];
  return (
    <View
      style={[
        styles.base,
        variant === "outline" ? styles.outline : styles.ghost,
        { padding: padValue },
        style,
      ]}
    >
      {children}
    </View>
  );
}

const styles = StyleSheet.create({
  base: {
    backgroundColor: theme.colors.elevated,
    borderRadius: controlShape.card,
    // Android: clip children to the rounded shape. GroupedList's square,
    // opaque rows paint over the 12dp corners and erase the outline there,
    // which reads as faded corners. Card has no elevation, so clipping costs
    // no shadow. iOS keeps its unclipped card.
    ...(IS_MATERIAL ? { overflow: "hidden" as const } : null),
  },
  // Android: Material 3's outlined card (1dp outline-variant, 12dp corners).
  outline: IS_MATERIAL
    ? { borderWidth: 1, borderColor: m3Colors.outlineVariant }
    : { borderWidth: theme.hairline, borderColor: theme.colors.hairline },
  ghost: {
    backgroundColor: "transparent",
  },
});
