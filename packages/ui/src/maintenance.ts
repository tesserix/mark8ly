// Maintenance mode (#1576). marketplace-api serves the state at
// GET /api/v1/maintenance (and /platform/api/v1/maintenance); every reader
// here fails open: any error means "not in maintenance".

export type MaintenanceSurface = "storefront" | "admin" | "onboarding";

export interface MaintenanceState {
  active: boolean;
  surfaces: string[];
  message: string | null;
  ends_at: string | null;
}

/** Same sentence as marketplace-api's maintenance.DefaultMessage. */
export const MAINTENANCE_DEFAULT_MESSAGE =
  "We're doing some planned maintenance and will be back soon.";

export const MAINTENANCE_OPEN: MaintenanceState = {
  active: false,
  surfaces: [],
  message: null,
  ends_at: null,
};

export function maintenanceBlocks(s: MaintenanceState, surface: MaintenanceSurface): boolean {
  return s.active && s.surfaces.includes(surface);
}

export function maintenanceMessage(s: MaintenanceState): string {
  return s.message?.trim() || MAINTENANCE_DEFAULT_MESSAGE;
}

/**
 * The line under the message: when it should be back, or that it is late.
 * A past ends_at never ends maintenance; only the API does. timeZone undefined
 * means the viewer's own zone (browser); servers pass "UTC".
 */
export function maintenanceEta(
  endsAt: string | null,
  now: Date = new Date(),
  timeZone?: string,
): string | null {
  if (!endsAt) return null;
  const at = new Date(endsAt);
  if (Number.isNaN(at.getTime())) return null;
  if (at.getTime() <= now.getTime()) return "We're taking a little longer than expected.";
  const when = new Intl.DateTimeFormat("en", {
    month: "short",
    day: "numeric",
    hour: "numeric",
    minute: "2-digit",
    timeZone,
    timeZoneName: "short",
  }).format(at);
  return `Expected back around ${when}.`;
}

/** Parses the API body; anything unexpected reads as open. */
export function parseMaintenance(body: unknown): MaintenanceState {
  const b = body as Partial<MaintenanceState> | null;
  if (!b || b.active !== true || !Array.isArray(b.surfaces)) return MAINTENANCE_OPEN;
  return {
    active: true,
    surfaces: b.surfaces.filter((s): s is string => typeof s === "string"),
    message: typeof b.message === "string" ? b.message : null,
    ends_at: typeof b.ends_at === "string" ? b.ends_at : null,
  };
}

/** One fetch of url; open on any failure. */
export async function fetchMaintenance(url: string, timeoutMs = 2000): Promise<MaintenanceState> {
  try {
    const res = await fetch(url, { cache: "no-store", signal: AbortSignal.timeout(timeoutMs) });
    if (!res.ok) return MAINTENANCE_OPEN;
    return parseMaintenance(await res.json());
  } catch {
    return MAINTENANCE_OPEN;
  }
}

/** fetchMaintenance behind a per-process cache of ttlMs (at most 30 s). */
export function maintenanceReader(url: string, ttlMs = 30_000): () => Promise<MaintenanceState> {
  let cached: { at: number; state: MaintenanceState } | null = null;
  return async () => {
    const now = Date.now();
    if (cached && now - cached.at < ttlMs) return cached.state;
    const state = await fetchMaintenance(url);
    cached = { at: now, state };
    return state;
  };
}
