import type { createApiClient } from "./client";
import { assistedStatusSchema, type AssistedStatus } from "./schemas/assisted";

/** Set up from files. The setup itself is a web flow; the app shows status and emails the link. */
export function createAssistedApi(client: ReturnType<typeof createApiClient>) {
  return {
    status: async (): Promise<AssistedStatus> =>
      (await client.get("/assisted-onboarding/status", undefined, assistedStatusSchema)).data,
    emailLink: () => client.post<void>("/assisted-onboarding/email-link", {}),
  };
}

export type { AssistedStatus };
