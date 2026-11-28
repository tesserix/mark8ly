import { describe, expect, it } from "vitest";

import { snapWidth } from "./widths";

describe("snapWidth", () => {
  it.each([
    [null, 1600],
    ["abc", 1600],
    ["0", 1600],
    ["100", 256],
    ["256", 256],
    ["700", 1080],
    ["5000", 1600],
  ])("%s -> %s", (w, want) => expect(snapWidth(w)).toBe(want));
});
