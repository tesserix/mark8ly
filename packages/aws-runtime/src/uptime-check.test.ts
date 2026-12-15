import { describe, expect, it } from "vitest";

import { metricRecord, parseTargets } from "./uptime-check";

describe("uptime-check", () => {
  it("parses targets and drops bad entries", () => {
    expect(parseTargets("home=https://mark8ly.com/, admin=https://admin.mark8ly.com/api/health,bad,x=http://insecure, =https://y")).toEqual([
      { name: "home", url: "https://mark8ly.com/" },
      { name: "admin", url: "https://admin.mark8ly.com/api/health" },
    ]);
    expect(parseTargets(undefined)).toEqual([]);
  });

  it("writes an embedded-metric record CloudWatch can read", () => {
    const r = JSON.parse(metricRecord("production", "home", false, 812, 1000));
    expect(r._aws.CloudWatchMetrics[0].Namespace).toBe("mark8ly/Uptime");
    expect(r._aws.CloudWatchMetrics[0].Dimensions).toEqual([["Stage", "Target"]]);
    expect(r).toMatchObject({ Stage: "production", Target: "home", Up: 0, LatencyMs: 812 });
    expect(JSON.parse(metricRecord("production", "home", true, 50)).Up).toBe(1);
  });
});
