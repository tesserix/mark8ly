// One locale per currency, so the server render and every shopper's browser
// format a price the same way. With the browser's locale (undefined), a USD
// price renders "$32.00" on the server and "US$32.00" in an en-AU or en-IN
// browser, and React reports a hydration mismatch. AUD, NZD and CAD use "en"
// on purpose: it prints A$, NZ$ and CA$ rather than a bare $ (#1601).
const MONEY_LOCALE: Record<string, string> = { INR: "en-IN", GBP: "en-GB", USD: "en-US" };

export function moneyLocale(currency: string): string {
  return MONEY_LOCALE[currency] ?? "en";
}
