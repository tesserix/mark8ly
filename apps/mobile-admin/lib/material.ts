import { Platform, StyleSheet, type ViewStyle } from "react-native";
import { theme } from "./theme";

/**
 * Material 3 on Android, the Paper · Ink · Moss look on iOS.
 *
 * The app's primitives (components/ui) read their platform-dependent shape,
 * colour and elevation from here, so a screen never branches on the OS
 * itself. Every `IS_MATERIAL ? a : b` below keeps `b` EXACTLY equal to the
 * value the component used before Android went Material: iOS must not move.
 *
 * The Material colour roles are derived from the brand palette rather than a
 * generated tonal scheme: moss is the primary, Paper the surface, and the
 * surface-container steps sit between Paper and Bone. Material 3 explicitly
 * allows brand typefaces, so Source Sans/Serif stay on Android too.
 */
export const IS_MATERIAL = Platform.OS === "android";

/** Material 3 colour roles, mapped onto the brand palette. */
export const m3Colors = {
  primary: theme.colors.accent,
  onPrimary: theme.colors.palette.white,
  primaryContainer: theme.colors.accentTint,
  onPrimaryContainer: "#132512",
  secondaryContainer: "#DCE5D3",
  onSecondaryContainer: "#1B2A19",
  surface: theme.colors.background,
  surfaceContainerLowest: theme.colors.palette.white,
  surfaceContainerLow: "#F2F0EA",
  surfaceContainer: "#EDEBE4",
  surfaceContainerHigh: "#E8E6DE",
  surfaceContainerHighest: theme.colors.border,
  onSurface: theme.colors.text,
  onSurfaceVariant: theme.colors.textSecondary,
  // 4.4:1 on Paper, so an outlined field or button edge reads as a control
  // (Material asks for 3:1 on component boundaries).
  outline: "#77756E",
  outlineVariant: "#CBC8BF",
  error: theme.colors.danger,
  /** Switch thumb when off: tertiary ink, AA against Paper and white cards. */
  switchThumbOff: theme.colors.textTertiary,
} as const;

/** Material 3 shape scale (dp). */
export const m3Shape = {
  extraSmall: 4,
  small: 8,
  medium: 12,
  large: 16,
  extraLarge: 28,
  full: 999,
} as const;

/**
 * Corner radius per kind of control. On iOS every value is the radius the
 * control already had (theme.radii.md), on Android the Material 3 shape for
 * that component.
 */
export const controlShape = {
  /** Buttons: Material 3 common buttons are fully rounded. */
  button: IS_MATERIAL ? m3Shape.full : theme.radii.md,
  /** Cards: medium. */
  card: IS_MATERIAL ? m3Shape.medium : theme.radii.md,
  /** Outlined text fields: extra small. */
  field: IS_MATERIAL ? m3Shape.extraSmall : theme.radii.md,
  /** Choice chips hand-built on screens: small. */
  chip: IS_MATERIAL ? m3Shape.small : theme.radii.md,
  /** Floating action button: large. */
  fab: IS_MATERIAL ? m3Shape.large : undefined,
} as const;

/**
 * Border for an unselected, hand-built choice control (chips, role cards).
 * iOS keeps its hairline in Bone; Android uses Material 3's 1dp outline, as
 * a 0.5dp Bone edge (~1.3:1 on Paper) is all but invisible there.
 */
export const controlOutline = {
  width: IS_MATERIAL ? 1 : theme.hairline,
  color: IS_MATERIAL ? m3Colors.outline : theme.colors.border,
} as const;

/**
 * Material 3 elevation levels as Android `elevation` (dp). Android draws the
 * shadow natively; iOS keeps its flat, hairline-ruled surfaces.
 */
export const m3Elevation = {
  level0: 0,
  level1: 1,
  level2: 3,
  level3: 6,
} as const;

/** Material 3 state-layer ripples (8-12% of the content colour). */
export const m3Ripple = {
  onSurface: { color: "rgba(14, 14, 12, 0.10)" },
  primary: { color: "rgba(45, 74, 43, 0.12)" },
  onPrimary: { color: "rgba(255, 255, 255, 0.20)" },
} as const;

/**
 * Bottom sheet chrome for @gorhom/bottom-sheet. Spread onto a
 * BottomSheetModal: on Android it is Material 3's modal bottom sheet
 * (surface-container-low, 28dp top corners, a 32x4 drag handle); on iOS it
 * is empty, so each sheet keeps exactly the chrome it had.
 */
export const sheetChrome: {
  backgroundStyle?: ViewStyle;
  handleIndicatorStyle?: ViewStyle;
  handleStyle?: ViewStyle;
} = IS_MATERIAL
  ? StyleSheet.create({
      backgroundStyle: {
        backgroundColor: m3Colors.surfaceContainerLow,
        borderTopLeftRadius: m3Shape.extraLarge,
        borderTopRightRadius: m3Shape.extraLarge,
      },
      handleIndicatorStyle: {
        width: 32,
        height: 4,
        borderRadius: 2,
        backgroundColor: m3Colors.onSurfaceVariant,
        opacity: 0.4,
      },
      // 12 + 4 + 8 = 24dp: gorhom's default handle height, which every
      // sheet's snap-point budget assumes (SHEET_HANDLE_HEIGHT). The old 16dp
      // top made the handle 28dp, so content-sized sheets came up 4dp short
      // and their last row/button slid under the system navigation bar.
      handleStyle: { paddingTop: 12, paddingBottom: 8 },
    })
  : {};

/** Height of the sheet's drag-handle area that snap-point budgets reserve (dp). */
export const SHEET_HANDLE_HEIGHT = 24;
