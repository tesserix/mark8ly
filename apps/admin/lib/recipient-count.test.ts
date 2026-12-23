import { expect, it } from "vitest";
import { recipientCount } from "./recipient-count";

it("says recipient for one, recipients otherwise", () => {
  expect(recipientCount(1)).toBe("1 recipient");
  expect(recipientCount(0)).toBe("0 recipients");
  expect(recipientCount(2400)).toBe("2,400 recipients");
});
