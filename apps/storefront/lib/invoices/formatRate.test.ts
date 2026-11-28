import { describe, expect, it } from "vitest";

import { formatRate } from "./InvoicePdf";

describe("formatRate", () => {
  it.each([
    ["0.18", "18%"],
    ["0.0825", "8.25%"],
    ["0.04875", "4.875%"],
    ["0.07", "7%"],
    ["0", "0%"],
    ["n/a", "n/a"],
  ])("%s -> %s", (rate, want) => expect(formatRate(rate)).toBe(want));
});
