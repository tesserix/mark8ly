import { View, TextInput, StyleSheet, type ViewStyle } from "react-native";
import { Search, X } from "lucide-react-native";
import { IconButton } from "./IconButton";
import { theme } from "@/lib/theme";
import { BODY_FONT_FAMILY } from "@/lib/fonts";
import { IS_MATERIAL, m3Colors, m3Shape } from "@/lib/material";

// Android: Material 3 search bar — a 56dp pill on surface-container-high
// with a 24dp leading icon and no outline.
const ICON_SIZE = IS_MATERIAL ? 24 : 16;
const ICON_COLOR = IS_MATERIAL ? m3Colors.onSurfaceVariant : theme.colors.textTertiary;

interface SearchFieldProps {
  value: string;
  onChangeText: (text: string) => void;
  placeholder?: string;
  style?: ViewStyle;
  accessibilityLabel?: string;
}

export function SearchField({
  value,
  onChangeText,
  placeholder = "Search...",
  style,
  accessibilityLabel,
}: SearchFieldProps) {
  return (
    <View style={[styles.wrapper, style]}>
      <Search size={ICON_SIZE} color={ICON_COLOR} strokeWidth={1.75} />
      <TextInput
        style={styles.input}
        placeholder={placeholder}
        placeholderTextColor={theme.colors.textTertiary}
        value={value}
        onChangeText={onChangeText}
        autoCapitalize="none"
        autoCorrect={false}
        returnKeyType="search"
        accessibilityLabel={accessibilityLabel ?? placeholder}
        clearButtonMode="never"
        cursorColor={IS_MATERIAL ? m3Colors.primary : undefined}
      />
      {value.length > 0 ? (
        <IconButton onPress={() => onChangeText("")} accessibilityLabel="Clear search">
          <X size={ICON_SIZE} color={ICON_COLOR} strokeWidth={1.75} />
        </IconButton>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  wrapper: IS_MATERIAL
    ? {
        flexDirection: "row",
        alignItems: "center",
        gap: theme.spacing.lg,
        backgroundColor: m3Colors.surfaceContainerHigh,
        borderRadius: m3Shape.full,
        paddingLeft: theme.spacing.lg,
        paddingRight: theme.spacing.xs,
        height: 56,
      }
    : {
        flexDirection: "row",
        alignItems: "center",
        gap: theme.spacing.sm,
        backgroundColor: theme.colors.elevated,
        borderRadius: theme.radii.md,
        borderWidth: theme.hairline,
        borderColor: theme.colors.hairline,
        paddingHorizontal: theme.spacing.md,
        height: theme.touchTarget,
      },
  input: {
    flex: 1,
    height: "100%",
    // BODY_FONT_FAMILY, not theme.fonts.sans — the latter is the OS system
    // font and is NOT what <Text preset="body"> renders through (see
    // lib/fonts.ts). Same gap FieldInput had (task 10).
    fontFamily: BODY_FONT_FAMILY,
    // Was a literal 14 (the old body scale) — orphaned by the type rescale
    // to native metrics, so typed search text rendered a step smaller than
    // the rows beneath it. theme.text.body.fontSize stays anchored to the
    // current scale.
    fontSize: theme.text.body.fontSize,
    color: theme.colors.text,
    paddingVertical: 0,
  },
});
