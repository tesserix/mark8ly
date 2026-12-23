import { describe, expect, it } from "vitest";
import { GENERIC_ERROR, userMessage } from "./user-message";

describe("userMessage", () => {
  it("keeps a plain sentence", () => {
    expect(userMessage(new Error("That code has expired."))).toBe("That code has expired.");
    expect(userMessage("The order status can't change once shipped.")).toBe("The order status can't change once shipped.");
    expect(userMessage("₹450.00 refunded to the buyer.")).toBe("₹450.00 refunded to the buyer.");
  });
  it.each([
    "marketplace-api: listMyStores 500",
    "HTTP 502",
    "Status 400",
    "service_unavailable",
    "invalid_token: link used",
    "upload failed: PUT returned 403",
    "<html>Bad gateway</html>",
    "Failed to fetch",
    "TypeError: NetworkError when attempting to fetch resource.",
    "",
  ])("hides %j", (m) => {
    expect(userMessage(new Error(m))).toBe(GENERIC_ERROR);
  });
  it("uses the caller's fallback and handles non-errors", () => {
    expect(userMessage({}, "Could not save.")).toBe("Could not save.");
  });
});
