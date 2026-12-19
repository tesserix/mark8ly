import { expect, it } from "vitest";
import { easyshipOrderEnabled } from "./easyship-orders";

it("only exposes Easyship actions for a matching enabled connection", () => {
  const active = {provider:"easyship",enabled:true};
  expect(easyshipOrderEnabled("easyship",[active])).toBe(true);
  expect(easyshipOrderEnabled("own",[active])).toBe(false);
  expect(easyshipOrderEnabled("easyship",[{...active,enabled:false}])).toBe(false);
  expect(easyshipOrderEnabled("easyship",[{...active,provider:"shipengine"}])).toBe(false);
  expect(easyshipOrderEnabled("easyship",[])).toBe(false);
});
