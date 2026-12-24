// F153: in VAT/GST countries the tax is already inside the prices, so it is
// shown as "Includes GST" under the total and never added to it.
// The order carries no country, so the tax name follows its currency.
const TAX_NAME: Record<string, string> = { AUD: "GST", NZD: "GST", SGD: "GST", GBP: "VAT", EUR: "VAT" };

export function taxRowLabel(inclusive: boolean | undefined, currency: string): string {
  if (!inclusive) return "Tax";
  const name = TAX_NAME[currency.toUpperCase()];
  return name ? `Includes ${name}` : "Includes tax";
}

// Currencies whose countries price tax-inclusive (migration 000220: AU, NZ, GB, IE, DE, FR, IT, ES, NL).
const INCLUSIVE_CURRENCIES = new Set(["AUD", "NZD", "GBP", "EUR"]);

/** Product price hint for stores whose shelf prices include tax; undefined otherwise. */
export function priceTaxHint(currency: string): string | undefined {
  const c = currency.toUpperCase();
  if (!INCLUSIVE_CURRENCIES.has(c)) return undefined;
  return `Include ${TAX_NAME[c]}. This is the price shoppers pay.`;
}
