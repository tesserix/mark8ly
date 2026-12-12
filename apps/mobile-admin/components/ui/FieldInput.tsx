import { useState } from "react";
import { TextInput, View, StyleSheet, type TextInputProps } from "react-native";
import {
  BottomSheetTextInput,
  useBottomSheetInternal,
} from "@gorhom/bottom-sheet";
import { Text } from "./Text";
import { theme } from "@/lib/theme";
import { BODY_FONT_FAMILY } from "@/lib/fonts";
import { IS_MATERIAL, controlShape, m3Colors } from "@/lib/material";

export function FieldLabel({ label }: { label: string }) {
  return (
    <Text preset="caption" color="textTertiary">
      {label}
    </Text>
  );
}

interface FieldInputProps extends TextInputProps {
  label?: string;
}

/**
 * The one text input for the product forms. Standardised on surfaceAlt so
 * create and edit can't drift again (they each used to redefine styles.input,
 * one on elevated and one on surfaceAlt).
 */
export function FieldInput({
  label,
  style,
  multiline,
  onFocus,
  onBlur,
  ...rest
}: FieldInputProps) {
  // Android draws Material 3's outlined text field, whose outline thickens
  // to 2dp in the primary colour while focused. iOS has no focus ring and
  // never reads this state.
  const [focused, setFocused] = useState(false);
  // Inside a bottom sheet this MUST be gorhom's own input. `keyboardBehavior`
  // only moves the sheet for an input gorhom knows about — it learns that from
  // BottomSheetTextInput registering focus on the internal context. A plain
  // react-native TextInput never registers, so the sheet stays put and the
  // keyboard covers the field: you can see the input but cannot type into it.
  //
  // Nine sheets render this component (block customer, refund, cancel reason,
  // review reply, category picker, option builder, variant value, email label,
  // new product), so the swap lives here rather than at each call site — a
  // per-sheet opt-in is one someone forgets on the tenth.
  //
  // `useBottomSheetInternal(true)` is the unsafe overload: it returns null
  // outside a sheet instead of throwing, which is what makes this safe to call
  // unconditionally from a component used on ordinary screens too.
  const Input = useBottomSheetInternal(true) ? BottomSheetTextInput : TextInput;
  return (
    <View style={styles.wrap}>
      {label ? <FieldLabel label={label} /> : null}
      <Input
        style={[
          styles.input,
          multiline ? styles.multiline : null,
          IS_MATERIAL && focused ? styles.focused : null,
          style,
        ]}
        placeholderTextColor={theme.colors.textTertiary}
        multiline={multiline}
        textAlignVertical={multiline ? "top" : "auto"}
        cursorColor={IS_MATERIAL ? m3Colors.primary : undefined}
        onFocus={(e) => {
          if (IS_MATERIAL) setFocused(true);
          onFocus?.(e);
        }}
        onBlur={(e) => {
          if (IS_MATERIAL) setFocused(false);
          onBlur?.(e);
        }}
        {...rest}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { gap: theme.spacing.xs },
  input: {
    // Android: Material 3 outlined text field — 56dp tall, 1dp outline,
    // 4dp corners, 16dp side padding, on the plain surface.
    minHeight: IS_MATERIAL ? 56 : 44,
    borderWidth: IS_MATERIAL ? 1 : theme.hairline,
    borderColor: IS_MATERIAL ? m3Colors.outline : theme.colors.border,
    borderRadius: controlShape.field,
    paddingHorizontal: IS_MATERIAL ? theme.spacing.lg : theme.spacing.sm,
    color: theme.colors.text,
    backgroundColor: IS_MATERIAL ? "transparent" : theme.colors.surfaceAlt,
    // Was absent — TextInput rendered at RN's default size in the system
    // font, silently skipping the `body` preset every other text surface in
    // the app goes through (see Text.tsx). TextInput can't take a NativeWind
    // preset className the way <Text> does, so this resolves to the same
    // real values `SearchField`'s input already anchors to `theme.text.body`.
    //
    // fontFamily is BODY_FONT_FAMILY, not theme.fonts.sans — the latter is
    // the OS system font and is NOT what <Text preset="body"> renders
    // through (see lib/fonts.ts).
    fontFamily: BODY_FONT_FAMILY,
    fontSize: theme.text.body.fontSize,
    lineHeight: theme.text.body.lineHeight,
  },
  multiline: {
    minHeight: 96,
    paddingTop: IS_MATERIAL ? theme.spacing.lg : theme.spacing.sm,
  },
  // 2dp primary outline; the extra 1dp comes out of the padding so the text
  // doesn't shift when the field takes focus.
  focused: {
    borderWidth: 2,
    borderColor: m3Colors.primary,
    paddingHorizontal: theme.spacing.lg - 1,
  },
});
