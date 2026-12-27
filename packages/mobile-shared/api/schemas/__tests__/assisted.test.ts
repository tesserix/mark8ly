import { describe, it, expect } from "vitest";
import { assistedStatusSchema } from "../assisted";

describe("assistedStatusSchema", () => {
  it("accepts the status the API sends", () => {
    expect(assistedStatusSchema.safeParse({ data: { status: "ready_to_check", kind: "ai", ai_enabled: true, open: true } }).success).toBe(true);
  });
  it("rejects a response without the envelope", () => {
    expect(assistedStatusSchema.safeParse({ status: "none", kind: "", ai_enabled: false, open: false }).success).toBe(false);
  });
});
