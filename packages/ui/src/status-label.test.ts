import { describe, expect, it } from "vitest";
import { statusLabel } from "./status-label";

describe("statusLabel", () => {
  it.each([
    ["in_progress", "In progress"],
    ["partially_refunded", "Partially refunded"],
    ["ACTIVE", "Active"],
    ["", "Unknown"],
    [undefined, "Unknown"],
  ])("%j → %j", (raw, want) => expect(statusLabel(raw)).toBe(want));
});
