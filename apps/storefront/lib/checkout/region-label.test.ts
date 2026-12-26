import { describe, expect, it } from "vitest";
import { regionLabel } from "./region-label";

describe("regionLabel", () => {
  it("names the field the way each country does", () => {
    expect(regionLabel("CA")).toBe("Province or territory");
    expect(regionLabel("au")).toBe("State or territory");
    expect(regionLabel("GB")).toBe("County");
  });

  it("falls back to the generic label", () => {
    expect(regionLabel("SE")).toBe("State / Region");
    expect(regionLabel("")).toBe("State / Region");
    expect(regionLabel(undefined)).toBe("State / Region");
  });
});
