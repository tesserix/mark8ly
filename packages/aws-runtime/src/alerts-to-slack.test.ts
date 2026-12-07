import { describe, expect, it } from "vitest";

import { formatAlert } from "./alerts-to-slack";

describe("alerts-to-slack", () => {
  it("formats a CloudWatch alarm", () => {
    const msg = JSON.stringify({
      AlarmName: "ApiErrors",
      NewStateValue: "ALARM",
      NewStateReason: "Threshold crossed",
      AlarmDescription: "API 5xx",
    });
    const text = formatAlert("development", msg);
    expect(text).toContain(":red_circle:");
    expect(text).toContain("[mark8ly development] ApiErrors* is ALARM");
    expect(text).toContain("API 5xx");
    expect(text).toContain("Threshold crossed");
  });

  it("passes through a non-alarm message", () => {
    expect(formatAlert("prod", "hello", "Test")).toBe("[mark8ly prod] Test: hello");
  });
});
