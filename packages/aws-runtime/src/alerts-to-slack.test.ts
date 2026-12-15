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
  it("an OK message says only that the alarm recovered", () => {
    const msg = JSON.stringify({
      AlarmName: "UptimeMarketing",
      NewStateValue: "OK",
      NewStateReason: "Threshold Crossed: 2 datapoints were not less than the threshold (1.0).",
      AlarmDescription: "https://mark8ly.com/ is not answering",
    });
    const text = formatAlert("production", msg);
    expect(text).toBe(":large_green_circle: *[mark8ly production] UptimeMarketing* is OK");
  });
});
