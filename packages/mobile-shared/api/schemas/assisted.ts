import { z } from "zod";

/**
 * From admin/assisted_onboarding.go MobileStatus: `{data: {status, kind, ai_enabled, open}}`.
 * Deliberately no files, plan or prices — the app only shows where setup stands.
 */
export const assistedStatusSchema = z.object({
  data: z.object({
    status: z.string(),
    kind: z.string(),
    ai_enabled: z.boolean(),
    open: z.boolean(),
  }),
});

export type AssistedStatus = z.infer<typeof assistedStatusSchema>["data"];
