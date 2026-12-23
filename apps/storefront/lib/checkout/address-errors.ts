import { isIndia, isInPhoneValid, isInPinValid } from "@/lib/checkout/phone";

export type AddressField = "first" | "last" | "line1" | "city" | "postal" | "phone" | "country";

/** The input each field's error belongs to, in the order they appear on the page. */
export const FIELD_INPUT_ID: Record<AddressField, string> = {
  first: "ship-first-name",
  last: "ship-last-name",
  line1: "ship-line1",
  city: "ship-city",
  postal: "ship-postal",
  phone: "ship-phone",
  country: "ship-country",
};

interface AddressLike {
  name: string;
  line1: string;
  city: string;
  postal_code: string;
  phone: string;
  country_code: string;
}

/** What's wrong with each address field, keyed in page order; empty when the address can be used. */
export function addressFieldErrors(a: AddressLike): Partial<Record<AddressField, string>> {
  const e: Partial<Record<AddressField, string>> = {};
  const name = a.name.trim().split(/\s+/).filter(Boolean);
  if (name.length === 0) e.first = "Enter your first name";
  if (name.length < 2) e.last = "Enter your last name";
  if (a.line1.trim() === "") e.line1 = "Enter your street address";
  if (a.city.trim() === "") e.city = "Enter your city";
  if (isIndia(a.country_code) && !isInPinValid(a.postal_code)) {
    e.postal = a.postal_code.trim() === "" ? "Enter your PIN code" : "Enter a valid 6-digit PIN code";
  }
  if (isIndia(a.country_code) && !isInPhoneValid(a.phone)) {
    e.phone =
      a.phone.trim() === ""
        ? "Enter your phone number"
        : "Enter a 10-digit Indian mobile starting with 6–9. A +91 prefix, spaces and dashes are fine.";
  }
  if (a.country_code.trim().length !== 2) e.country = "Select your country";
  return e;
}

export function emailError(email: string): string | undefined {
  const v = email.trim();
  if (v === "") return "Enter your email address";
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(v)) return "Enter a valid email address, like you@example.com";
  return undefined;
}
