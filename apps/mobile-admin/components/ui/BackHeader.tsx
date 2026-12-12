import type { ReactNode } from "react";
import { View, StyleSheet } from "react-native";
import { useRouter } from "expo-router";
import { BackGlyph } from "./BackGlyph";
import { IconButton } from "./IconButton";
import { Text } from "./Text";
import { theme } from "@/lib/theme";
import { IS_MATERIAL } from "@/lib/material";

// Android: Material 3 small top app bar — arrow, then a start-aligned title,
// 64dp tall, no divider. iOS keeps the centred navigation-bar title.
const TITLE_ALIGN = IS_MATERIAL ? "left" : "center";

interface BackHeaderProps {
  title?: string;
  eyebrow?: string;
  rightSlot?: ReactNode;
}

// The screen's <Screen> wrapper already applies the top safe-area inset, so
// BackHeader (its first child) sits below the status bar without adding its
// own inset — adding one here double-pads the top.
export function BackHeader({ title, eyebrow, rightSlot }: BackHeaderProps) {
  const router = useRouter();

  return (
    <View style={styles.wrap}>
      <IconButton onPress={() => router.back()} accessibilityLabel="Go back">
        <BackGlyph />
      </IconButton>
      <View style={styles.center}>
        {eyebrow ? (
          <Text preset="eyebrow" color="textTertiary" align={TITLE_ALIGN}>
            {eyebrow}
          </Text>
        ) : null}
        {title ? (
          <Text
            preset={IS_MATERIAL ? "h3" : "bodyEmphasis"}
            color="text"
            align={TITLE_ALIGN}
            numberOfLines={1}
          >
            {title}
          </Text>
        ) : null}
      </View>
      <View style={styles.right}>{rightSlot}</View>
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: {
    flexDirection: "row",
    alignItems: "center",
    paddingHorizontal: theme.spacing.sm,
    // minHeight, not height: 48pt fits the eyebrow+title text on iOS, but
    // Android's includeFontPadding adds ~4-6pt per Text node, which would
    // clip a fixed 48 with an eyebrow present (35 screens pass one).
    minHeight: IS_MATERIAL ? 64 : 48,
    ...(IS_MATERIAL
      ? { paddingHorizontal: theme.spacing.xs }
      : { borderBottomWidth: theme.hairline, borderBottomColor: theme.colors.hairline }),
    backgroundColor: theme.colors.background,
  },
  center: {
    flex: 1,
    alignItems: IS_MATERIAL ? "flex-start" : "center",
    paddingHorizontal: theme.spacing.sm,
  },
  // minWidth, NOT width: a fixed 44 is wide enough for the back chevron but not
  // for a text rightSlot — "Saving…"/"Saved" wrapped to two lines ("Save"/"d"),
  // and "Mark all" on the notifications screen has the same problem. `center`
  // is flex:1 so it yields the space; this can only ever grow the slot.
  right: { minWidth: 44, alignItems: "flex-end", paddingRight: theme.spacing.sm },
});
