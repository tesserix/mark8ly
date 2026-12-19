import type { ShippingConfig } from "@/lib/api/settings-api";

export function easyshipOrderEnabled(
  carrier: string | null | undefined,
  configs: Pick<ShippingConfig, "provider" | "enabled">[],
) {
  return carrier === "easyship" && configs.some(cfg => cfg.provider === "easyship" && cfg.enabled);
}
