"use client";

import { useState } from "react";
import {
  buildWatermarkSvg,
  type WatermarkMarkInput,
  type WatermarkPlacement,
  type WatermarkSize,
} from "@repo/ui/watermark";
import type { StoreBranding } from "@/lib/api/marketplace-api";
import { FieldLabel, SectionHeader, ToggleSwitch } from "./BrandingSettingsClient";

const PLACEMENTS: [WatermarkPlacement, string][] = [
  ["top-left", "Top left"],
  ["top-right", "Top right"],
  ["bottom-left", "Bottom left"],
  ["bottom-right", "Bottom right"],
  ["centre", "Centre"],
  ["repeated", "Repeated"],
];
const SIZES: [WatermarkSize, string][] = [
  ["small", "Small"],
  ["medium", "Medium"],
  ["large", "Large"],
];

// Mirrors the storefront's isAllowedLogoUrl (apps/storefront/lib/watermark/handler.ts).
// The preview injects the SVG as HTML and the builder does not check the href scheme.
const LOGO_HOSTS = ["storage.googleapis.com", "cdn.mark8ly.com"];
const DEV_LOGO_HOSTS = ["localhost", "fake-gcs-server"];
function isAllowedLogoUrl(u: string): boolean {
  let url: URL;
  try {
    url = new URL(u);
  } catch {
    return false;
  }
  if (url.username || url.password) return false;
  const h = url.hostname;
  if (url.protocol === "https:" && !url.port && (LOGO_HOSTS.includes(h) || h.endsWith(".storage.googleapis.com"))) return true;
  return (
    process.env.NODE_ENV !== "production" &&
    (url.protocol === "http:" || url.protocol === "https:") &&
    DEV_LOGO_HOSTS.includes(h)
  );
}

function Radio({
  name, label, value, checked, disabled, onSelect,
}: {
  name: string; label: string; value: string; checked: boolean; disabled: boolean; onSelect: () => void;
}) {
  return (
    <label className="inline-flex items-center gap-2 text-sm text-foreground">
      <input type="radio" name={name} value={value} checked={checked} disabled={disabled} onChange={onSelect} />
      {label}
    </label>
  );
}

export function WatermarkTab({
  form,
  patch,
  editable,
  previewImageUrl,
  storeName = "",
}: {
  form: StoreBranding;
  patch: (u: Partial<StoreBranding>) => void;
  editable: boolean;
  previewImageUrl: string | null;
  storeName?: string;
}) {
  const [natural, setNatural] = useState({ width: 800, height: 600 });
  const hasLogo = !!form.logo_url;
  const mark: WatermarkMarkInput =
    form.watermark_mark === "logo" && form.logo_url && isAllowedLogoUrl(form.logo_url)
      ? { kind: "logo", href: form.logo_url }
      : { kind: "text", text: storeName };
  const svg = buildWatermarkSvg({
    ...natural,
    placement: form.watermark_placement,
    size: form.watermark_size,
    opacity: form.watermark_opacity,
    mark,
  });
  const off = !editable;

  return (
    <div className="space-y-8">
      <SectionHeader
        title="Watermark"
        description="Makes copying your photos harder. It can't stop screenshots or someone determined to remove it."
      />
      <div className="grid gap-8 lg:grid-cols-2">
        <div className="space-y-6">
          <div className="flex items-center justify-between gap-4">
            <span id="wm-toggle-label" className="text-sm font-medium text-foreground">
              Watermark product images
            </span>
            <ToggleSwitch
              label="Watermark product images"
              checked={form.watermark_enabled}
              onChange={(v) => patch({ watermark_enabled: v })}
              disabled={off}
            />
          </div>

          <fieldset className="space-y-2" disabled={off}>
            <legend className="text-sm font-medium text-foreground">Mark</legend>
            <div className="flex gap-4">
              <Radio name="wm-mark" label="Shop logo" value="logo" checked={form.watermark_mark === "logo"} disabled={off || !hasLogo} onSelect={() => patch({ watermark_mark: "logo" })} />
              <Radio name="wm-mark" label="Shop name" value="name" checked={form.watermark_mark === "name"} disabled={off} onSelect={() => patch({ watermark_mark: "name" })} />
            </div>
            {!hasLogo && (
              <p className="text-xs text-foreground-secondary">Add a shop logo on the Identity tab to use it here.</p>
            )}
          </fieldset>

          <fieldset className="space-y-2" disabled={off}>
            <legend className="text-sm font-medium text-foreground">Placement</legend>
            <div className="grid grid-cols-2 gap-2">
              {PLACEMENTS.map(([v, l]) => (
                <Radio key={v} name="wm-placement" label={l} value={v} checked={form.watermark_placement === v} disabled={off} onSelect={() => patch({ watermark_placement: v })} />
              ))}
            </div>
          </fieldset>

          <fieldset className="space-y-2" disabled={off}>
            <legend className="text-sm font-medium text-foreground">Size</legend>
            <div className="flex gap-4">
              {SIZES.map(([v, l]) => (
                <Radio key={v} name="wm-size" label={l} value={v} checked={form.watermark_size === v} disabled={off} onSelect={() => patch({ watermark_size: v })} />
              ))}
            </div>
          </fieldset>

          <div className="space-y-1.5">
            <FieldLabel htmlFor="wm-opacity">Opacity</FieldLabel>
            <div className="flex items-center gap-3">
              <input
                id="wm-opacity"
                type="range"
                min={10}
                max={60}
                step={5}
                value={form.watermark_opacity}
                disabled={off}
                onChange={(e) => patch({ watermark_opacity: Number(e.target.value) })}
              />
              <span className="text-sm tabular-nums text-foreground-secondary">{form.watermark_opacity}%</span>
            </div>
          </div>
        </div>

        <div className="relative overflow-hidden rounded-md" aria-label="Watermark preview">
          {previewImageUrl ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img
              src={previewImageUrl}
              alt="Preview of your first product"
              className="block w-full"
              onLoad={(e) => {
                const { naturalWidth: width, naturalHeight: height } = e.currentTarget;
                if (width && height) setNatural({ width, height });
              }}
            />
          ) : (
            <div className="aspect-[4/3] bg-neutral-200" />
          )}
          {form.watermark_enabled && (
            <div
              aria-hidden="true"
              className="pointer-events-none absolute inset-0 [&>svg]:h-full [&>svg]:w-full"
              dangerouslySetInnerHTML={{ __html: svg }}
            />
          )}
        </div>
      </div>
    </div>
  );
}
