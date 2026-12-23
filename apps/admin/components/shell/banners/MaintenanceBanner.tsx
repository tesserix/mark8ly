/**
 * MaintenanceBanner — shown on every admin page while Tesserix has the admin
 * surface in planned maintenance (#1576). Writes are refused server-side
 * (503 maintenance); this only explains why. Polls /api/maintenance every
 * 30 s, so it appears and clears within about a minute. Not dismissible.
 */
"use client";

import { useQuery } from "@tanstack/react-query";
import {
  MAINTENANCE_OPEN,
  maintenanceBlocks,
  maintenanceEta,
  maintenanceMessage,
  parseMaintenance,
  type MaintenanceState,
} from "@repo/ui/maintenance";
import { BannerShell } from "./BannerShell";

export const MAINTENANCE_PAUSED = "You can view your store, but changes are paused until we're back.";

export function MaintenanceBanner() {
  const { data } = useQuery<MaintenanceState>({
    queryKey: ["maintenance"],
    queryFn: async () => {
      try {
        const res = await fetch("/api/maintenance", { credentials: "include" });
        return res.ok ? parseMaintenance(await res.json()) : MAINTENANCE_OPEN;
      } catch {
        return MAINTENANCE_OPEN;
      }
    },
    refetchInterval: 30_000,
    staleTime: 30_000,
  });
  if (!data || !maintenanceBlocks(data, "admin")) return null;
  const eta = maintenanceEta(data.ends_at);
  return (
    <div data-testid="maintenance-banner">
      <BannerShell
        tone="warning"
        heading="Planned maintenance"
        body={[maintenanceMessage(data), MAINTENANCE_PAUSED, eta].filter(Boolean).join(" ")}
      />
    </div>
  );
}
