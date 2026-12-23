import { expect, it } from "vitest";
import { shopperIpHeader } from "./_proxy";

it("passes the shopper's first forwarded IP on, or nothing", () => {
  expect(shopperIpHeader(new Headers({ "x-forwarded-for": "203.0.113.7, 10.0.0.1" }))).toEqual({ "X-Forwarded-For": "203.0.113.7" });
  expect(shopperIpHeader(new Headers({ "x-real-ip": "198.51.100.2" }))).toEqual({ "X-Forwarded-For": "198.51.100.2" });
  expect(shopperIpHeader(new Headers())).toEqual({});
});
