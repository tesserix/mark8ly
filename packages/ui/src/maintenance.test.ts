import { describe, expect, it } from "vitest";

import { MAINTENANCE_DEFAULT_MESSAGE, maintenanceEta, maintenanceMessage, parseMaintenance } from "./maintenance";

describe("maintenance helpers", () => {
  const now = new Date("2026-12-24T12:00:00Z");

  it("eta: none, future, past", () => {
    expect(maintenanceEta(null, now)).toBeNull();
    expect(maintenanceEta("not a date", now)).toBeNull();
    expect(maintenanceEta("2026-12-24T14:00:00Z", now, "UTC")).toBe("Expected back around Dec 24, 2:00 PM UTC.");
    expect(maintenanceEta("2026-12-24T11:00:00Z", now)).toBe("We're taking a little longer than expected.");
  });

  it("falls back to the default message", () => {
    expect(maintenanceMessage(parseMaintenance({ active: true, surfaces: ["admin"], message: null }))).toBe(
      MAINTENANCE_DEFAULT_MESSAGE,
    );
  });

  it("reads anything unexpected as open", () => {
    for (const body of [null, "x", {}, { active: "true", surfaces: ["admin"] }, { active: true }]) {
      expect(parseMaintenance(body).active).toBe(false);
    }
  });
});
