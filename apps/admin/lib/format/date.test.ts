import { describe, expect, it } from "vitest";
import { formatStoreDate, storeLocalToISO } from "./date";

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

describe("storeLocalToISO", () => {
  it("reads a picked date and time as the store's wall clock", () => {
    // 23:59 in Brussels in winter (UTC+1) is 22:59 UTC.
    expect(storeLocalToISO("2027-02-28T23:59", "Europe/Brussels")).toBe("2027-02-28T22:59:00.000Z");
    // Kolkata is UTC+5:30, so midnight is the evening before in UTC.
    expect(storeLocalToISO("2027-02-01T00:00", "Asia/Kolkata")).toBe("2027-01-31T18:30:00.000Z");
  });
  it("uses the offset in force on that day, not today's", () => {
    // Brussels is on summer time (UTC+2) by July.
    expect(storeLocalToISO("2027-07-01T12:00", "Europe/Brussels")).toBe("2027-07-01T10:00:00.000Z");
    // The day the clocks go forward: 23:59 is already UTC+2.
    expect(storeLocalToISO("2027-03-28T23:59", "Europe/Brussels")).toBe("2027-03-28T21:59:00.000Z");
  });
  it("returns empty for missing or bad input", () => {
    expect(storeLocalToISO("", "Europe/Brussels")).toBe("");
    expect(storeLocalToISO("nope", "Europe/Brussels")).toBe("");
  });
});
