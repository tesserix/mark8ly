// Maintenance mode (#1576) for sign-up. The platform service (under the same
// base URL as the rest of onboarding's API calls) serves the state; any
// failure reads as open, and the sign-up endpoints refuse server-side anyway.
import {
  maintenanceBlocks,
  maintenanceEta,
  maintenanceReader,
  type MaintenanceState,
} from "@repo/ui/maintenance";

import { config } from "./config";

export const SIGNUPS_PAUSED = "New sign-ups are paused for planned maintenance. Please try again soon.";

export const readMaintenance = maintenanceReader(`${config.platformApiUrl}/api/v1/maintenance`);

/** The paused notice for state, or null when sign-ups are open. */
export function signupPaused(state: MaintenanceState, now: Date = new Date()): { text: string; eta: string | null } | null {
  if (!maintenanceBlocks(state, "onboarding")) return null;
  // Server-rendered, so the time is in UTC with its zone named.
  return { text: SIGNUPS_PAUSED, eta: maintenanceEta(state.ends_at, now, "UTC") };
}
