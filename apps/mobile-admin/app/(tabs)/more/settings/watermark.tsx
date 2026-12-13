import { useState } from "react";
import { ActivityIndicator, Alert, Pressable, ScrollView, StyleSheet, View } from "react-native";
import { Switch } from "@/components/ui/Switch";
import { SvgXml } from "react-native-svg";
import { ApiError } from "@repo/mobile-shared/api/client";
import type { Branding } from "@repo/mobile-shared/api/types";
import type { BrandingUpdateBody } from "@repo/mobile-shared/api/branding";
import { useTenantStore } from "@repo/mobile-shared/stores/tenant-store";
import { BackHeader, Eyebrow, Screen, Text } from "@/components/ui";
import { useDockClearance } from "@/components/navigation/dock-metrics";
import { useBranding, useUpdateBranding } from "@/lib/hooks/use-branding";
import { buildWatermarkSvg, isAllowedLogoUrl } from "@/lib/watermark";
import { theme } from "@/lib/theme";
import { controlOutline, controlShape } from "@/lib/material";

type Settings = Required<Pick<BrandingUpdateBody,
  | "watermark_enabled" | "watermark_mark" | "watermark_placement" | "watermark_size"
  | "watermark_opacity" | "watermark_color" | "watermark_direction">>;

const PLACEMENTS: [Settings["watermark_placement"], string][] = [
  ["top-left", "Top left"], ["top-right", "Top right"], ["bottom-left", "Bottom left"],
  ["bottom-right", "Bottom right"], ["centre", "Centre"], ["repeated", "Repeated"],
];
const SIZES: [Settings["watermark_size"], string][] = [["small", "Small"], ["medium", "Medium"], ["large", "Large"]];
const COLORS: [Settings["watermark_color"], string][] = [["original", "Original"], ["white", "White"], ["dark", "Dark"]];
const DIRECTIONS: [Settings["watermark_direction"], string][] = [
  ["diagonal", "Diagonal"], ["horizontal", "Horizontal"], ["vertical", "Vertical"],
];
// The web slider's range (10 to 60 percent), in steps a thumb can hit.
const OPACITIES = [10, 20, 30, 40, 50, 60] as const;

const PREVIEW = { width: 800, height: 600 };

/**
 * Product image watermark, the phone's version of Branding > Watermark on the
 * web. The preview uses the storefront's own SVG builder, so it shows what
 * shoppers will see.
 */
export default function WatermarkScreen() {
  const { data: branding, isLoading, error } = useBranding();
  return (
    <Screen>
      <BackHeader eyebrow="SETTINGS" title="Watermark" />
      {error ? (
        <View style={styles.centered}>
          <Text preset="h3" color="danger">Failed to load watermark settings</Text>
        </View>
      ) : isLoading || !branding ? (
        <View style={styles.centered}>
          <ActivityIndicator size="small" color={theme.colors.text} />
        </View>
      ) : (
        <WatermarkForm key={branding.id} branding={branding} />
      )}
    </Screen>
  );
}

function pick(b: Branding): Settings {
  return {
    watermark_enabled: b.watermark_enabled,
    watermark_mark: b.watermark_mark,
    watermark_placement: b.watermark_placement,
    watermark_size: b.watermark_size,
    watermark_opacity: b.watermark_opacity,
    watermark_color: b.watermark_color,
    watermark_direction: b.watermark_direction,
  };
}

function WatermarkForm({ branding }: { branding: Branding }) {
  const update = useUpdateBranding();
  const dockPad = useDockClearance();
  const storeName = useTenantStore((s) => s.activeStore?.name) ?? "";
  const [s, setS] = useState<Settings>(() => pick(branding));
  const set = (patch: Partial<Settings>) => setS((prev) => ({ ...prev, ...patch }));
  const off = !s.watermark_enabled;
  const logoOk = !!branding.logo_url && isAllowedLogoUrl(branding.logo_url, __DEV__);

  const svg = buildWatermarkSvg({
    ...PREVIEW,
    placement: s.watermark_placement,
    size: s.watermark_size,
    opacity: s.watermark_opacity,
    color: s.watermark_color,
    direction: s.watermark_direction,
    mark: s.watermark_mark === "logo" && logoOk ? { kind: "logo", href: branding.logo_url! } : { kind: "text", text: storeName || "Your store" },
  });

  const save = () =>
    update.mutate(s, {
      onSuccess: () => Alert.alert("Saved", "New product images will carry this watermark."),
      onError: (err) => Alert.alert("Couldn't save", err instanceof ApiError ? err.message : "Please try again."),
    });

  return (
    <ScrollView contentContainerStyle={[styles.scroll, { paddingBottom: dockPad }]}>
      <View style={styles.row}>
        <View style={styles.flex}>
          <Text preset="bodyEmphasis">Watermark product images</Text>
          <Text preset="caption" color="textTertiary">Shown on your storefront's product photos.</Text>
        </View>
        <Switch value={s.watermark_enabled} onValueChange={(v) => set({ watermark_enabled: v })} accessibilityLabel="Watermark product images" />
      </View>

      <View style={[styles.preview, off && styles.dim]} accessibilityLabel="Watermark preview" accessible>
        <SvgXml xml={svg} width="100%" height="100%" />
      </View>

      <Choices
        label="Mark"
        disabled={off}
        value={s.watermark_mark}
        options={[["logo", logoOk ? "Logo" : "Logo (add one on the web)"], ["name", "Store name"]]}
        isDisabled={(v) => v === "logo" && !logoOk}
        onSelect={(v) => set({ watermark_mark: v })}
      />
      <Choices label="Placement" disabled={off} value={s.watermark_placement} options={PLACEMENTS} onSelect={(v) => set({ watermark_placement: v })} />
      {s.watermark_placement === "repeated" ? (
        <Choices label="Direction" disabled={off} value={s.watermark_direction} options={DIRECTIONS} onSelect={(v) => set({ watermark_direction: v })} />
      ) : null}
      <Choices label="Size" disabled={off} value={s.watermark_size} options={SIZES} onSelect={(v) => set({ watermark_size: v })} />
      <Choices label="Colour" disabled={off} value={s.watermark_color} options={COLORS} onSelect={(v) => set({ watermark_color: v })} />
      <Choices
        label="Opacity"
        disabled={off}
        value={String(nearestOpacity(s.watermark_opacity))}
        options={OPACITIES.map((o) => [String(o), `${o}%`] as [string, string])}
        onSelect={(v) => set({ watermark_opacity: Number(v) })}
      />

      <Pressable style={[styles.btn, update.isPending && styles.dim]} onPress={save} disabled={update.isPending} accessibilityRole="button">
        {update.isPending ? (
          <ActivityIndicator size="small" color={theme.colors.inverse} />
        ) : (
          <Text preset="bodyEmphasis" color="inverse">Save</Text>
        )}
      </Pressable>
    </ScrollView>
  );
}

function nearestOpacity(v: number): number {
  return OPACITIES.reduce((best, o) => (Math.abs(o - v) < Math.abs(best - v) ? o : best), OPACITIES[0]);
}

function Choices<T extends string>({
  label, value, options, onSelect, disabled, isDisabled,
}: {
  label: string;
  value: T;
  options: ReadonlyArray<[T, string]>;
  onSelect: (v: T) => void;
  disabled: boolean;
  isDisabled?: (v: T) => boolean;
}) {
  return (
    <View style={styles.group}>
      <Eyebrow label={label} />
      <View style={styles.chips} accessibilityRole="radiogroup" accessibilityLabel={label}>
        {options.map(([v, l]) => {
          const selected = v === value;
          const blocked = disabled || (isDisabled?.(v) ?? false);
          return (
            <Pressable
              key={v}
              onPress={() => onSelect(v)}
              disabled={blocked}
              style={[styles.chip, selected && styles.chipSelected, blocked && styles.dim]}
              accessibilityRole="radio"
              accessibilityState={{ selected, disabled: blocked }}
              accessibilityLabel={`${label}: ${l}`}
            >
              <Text preset="caption" color={selected ? "inverse" : "text"}>{l}</Text>
            </Pressable>
          );
        })}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  scroll: { padding: theme.spacing.lg, gap: theme.spacing.lg },
  centered: { flex: 1, alignItems: "center", justifyContent: "center" },
  row: { flexDirection: "row", alignItems: "center", gap: theme.spacing.md },
  flex: { flex: 1 },
  preview: {
    aspectRatio: PREVIEW.width / PREVIEW.height,
    borderRadius: theme.radii.md,
    backgroundColor: theme.colors.surfaceAlt,
    overflow: "hidden",
  },
  group: { gap: theme.spacing.xs },
  chips: { flexDirection: "row", flexWrap: "wrap", gap: theme.spacing.xs },
  chip: {
    borderWidth: controlOutline.width,
    borderColor: controlOutline.color,
    borderRadius: controlShape.chip,
    paddingHorizontal: theme.spacing.sm,
    paddingVertical: theme.spacing.xs,
  },
  chipSelected: { backgroundColor: theme.colors.text, borderColor: theme.colors.text },
  dim: { opacity: 0.4 },
  btn: {
    height: 48,
    borderRadius: controlShape.button,
    backgroundColor: theme.colors.text,
    alignItems: "center",
    justifyContent: "center",
  },
});
