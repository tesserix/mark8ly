import { Switch as RNSwitch, type SwitchProps } from "react-native";
import { IS_MATERIAL, m3Colors } from "@/lib/material";

/**
 * The app's toggle. On iOS it is React Native's Switch with exactly the props
 * the caller passed. On Android it is coloured as a Material 3 switch.
 *
 * Android's native switch takes ONE thumb colour for both states and fills
 * whatever the caller leaves unset from the system theme, so a moss "on"
 * track got a theme-tinted thumb that all but vanished into it, and the "off"
 * state was a pale thumb on a pale track. Every Android colour is set here
 * explicitly, the thumb per state, so the result does not depend on the
 * device theme or on light/dark mode:
 *
 *  - on:  white thumb on the caller's "on" track (moss by default), >= 7:1
 *  - off: tertiary-ink thumb (#5C5953, ~6.9:1 on a white card, ~6.3:1 on
 *         Paper) on an outline-variant track
 */
export function Switch({ value, trackColor, thumbColor, ...rest }: SwitchProps) {
  if (!IS_MATERIAL) {
    return <RNSwitch value={value} trackColor={trackColor} thumbColor={thumbColor} {...rest} />;
  }
  return (
    <RNSwitch
      value={value}
      trackColor={{
        false: m3Colors.outlineVariant,
        true: trackColor?.true ?? m3Colors.primary,
      }}
      thumbColor={value ? m3Colors.onPrimary : m3Colors.switchThumbOff}
      {...rest}
    />
  );
}
