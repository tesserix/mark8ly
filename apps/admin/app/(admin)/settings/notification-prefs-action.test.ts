import { beforeEach, describe, expect, it, vi } from "vitest";

const { hdrs, update } = vi.hoisted(() => ({
  hdrs: new Map<string, string>(),
  update: vi.fn(async () => ({ ok: true })),
}));
vi.mock("next/headers", () => ({ headers: async () => ({ get: (k: string) => hdrs.get(k) ?? null }) }));
vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/auth/serverSession", () => ({ canEditSettings: () => false, resolveStoreId: async () => "s1" }));
vi.mock("@/lib/api/settings-tier2-api", () => ({ updateNotificationPreferences: update }));

import { updateNotificationPreferencesAction } from "./actions";

// The API lets staff change notification preferences (NotificationsEditRole).
describe("updateNotificationPreferencesAction", () => {
  beforeEach(() => {
    update.mockClear();
    hdrs.set("x-session-user-id", "u1");
    hdrs.set("x-session-tenant-id", "t1");
  });

  it("saves for staff", async () => {
    hdrs.set("x-session-role", "staff");
    await expect(updateNotificationPreferencesAction({})).resolves.toEqual({ ok: true });
    expect(update).toHaveBeenCalledOnce();
  });

  it("refuses a viewer", async () => {
    hdrs.set("x-session-role", "viewer");
    const r = await updateNotificationPreferencesAction({});
    expect(r.ok).toBe(false);
    expect(update).not.toHaveBeenCalled();
  });
});
