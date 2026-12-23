import { expect, it } from "vitest";
import { isOwnOrderActionRecent, markOwnOrderAction } from "./own-order-action";

it("quiets order-page toasts for 30 seconds after the shopper's own action", () => {
  markOwnOrderAction(1_000);
  expect(isOwnOrderActionRecent(1_000 + 29_000)).toBe(true);
  expect(isOwnOrderActionRecent(1_000 + 31_000)).toBe(false);
});
