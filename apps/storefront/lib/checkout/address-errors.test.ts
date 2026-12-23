import { describe, expect, it } from "vitest";
import { addressFieldErrors, emailError } from "./address-errors";

const ok = { name: "Test Buyer", line1: "21 Marine Drive", city: "Mumbai", postal_code: "400020", phone: "9820012345", country_code: "IN" };

describe("addressFieldErrors", () => {
  it("a complete Indian address has no errors", () => {
    expect(addressFieldErrors(ok)).toEqual({});
  });
  it("an empty Indian address flags every required field", () => {
    const e = addressFieldErrors({ name: "", line1: "", city: "", postal_code: "", phone: "", country_code: "IN" });
    expect(Object.keys(e)).toEqual(["first", "last", "line1", "city", "postal", "phone"]);
    expect(e.phone).toBe("Enter your phone number");
  });
  it("a single name asks only for the last name", () => {
    expect(addressFieldErrors({ ...ok, name: "Asha" })).toEqual({ last: "Enter your last name" });
  });
  it("a wrong PIN and phone say what format is expected", () => {
    const e = addressFieldErrors({ ...ok, postal_code: "4000", phone: "12345" });
    expect(e.postal).toBe("Enter a valid 6-digit PIN code");
    expect(e.phone).toMatch(/10-digit Indian mobile/);
  });
  it("outside India phone and postcode are optional", () => {
    expect(addressFieldErrors({ ...ok, country_code: "AU", postal_code: "", phone: "" })).toEqual({});
  });
});

describe("emailError", () => {
  it.each([["", "Enter your email address"], ["asha@", "Enter a valid email address, like you@example.com"], ["asha@example.com", undefined]])(
    "%j", (v, want) => expect(emailError(v)).toBe(want),
  );
});
