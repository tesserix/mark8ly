import { describe, expect, it } from "vitest";
import { safeNextPath } from "./signed-in-redirect";

describe("safeNextPath", () => {
  it.each([
    [undefined, "/account"],
    ["/account/orders/abc", "/account/orders/abc"],
    ["//evil.example", "/account"],
    ["/\\evil.example", "/account"],
    ["https://evil.example", "/account"],
  ])("%j → %j", (input, want) => expect(safeNextPath(input)).toBe(want));
});
