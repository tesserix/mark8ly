import { describe, it, expect } from "vitest";
import { slugAdminHost } from "./mark8ly-host";

describe("slugAdminHost", () => {
  it.each([
    ["admin.mark8ly.com", "acme-admin.mark8ly.com"],
    ["admin.dev.mark8ly.com", "acme-admin.dev.mark8ly.com"],
    ["admin-uat.mark8ly.com", "acme-admin-uat.mark8ly.com"],
    ["admin.lvh.me", "acme-admin.lvh.me"],
  ])("sends %s to %s", (host, want) => {
    expect(slugAdminHost(host, "acme")).toBe(want);
  });
});
