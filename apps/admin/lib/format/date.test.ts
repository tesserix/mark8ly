import { describe, expect, it } from "vitest";
import { formatStoreDate } from "./date";

describe("formatStoreDate", () => {
  it("shows the date and time in the store's timezone, day first", () => {
    // 01:30 UTC is 12:30 pm in Sydney (AEDT, UTC+11) on the same day.
    expect(formatStoreDate("2026-12-24T01:30:37Z", "Australia/Sydney", true)).toBe("24 Dec 2026, 12:30 pm");
    expect(formatStoreDate("2026-12-24T01:30:37Z", "Australia/Sydney")).toBe("24 Dec 2026");
  });
  it("crosses the date line for the store, not the viewer", () => {
    expect(formatStoreDate("2026-12-23T20:00:00Z", "Australia/Sydney")).toBe("24 Dec 2026");
  });
  it("returns empty for missing or bad input", () => {
    expect(formatStoreDate(null, "Australia/Sydney")).toBe("");
    expect(formatStoreDate("nope", "Australia/Sydney")).toBe("");
  });
});
