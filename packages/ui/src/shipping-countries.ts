// Countries a store may be created in: those a tested shipping carrier can fulfil. Mirrors the
// carriers' own SupportedCountries() in services/marketplace-api/internal/shipping:
//   - ShipEngine: AU, CA, DE, ES, FR, GB, IE, IT, NL, NZ, US
//   - Delhivery:  IN
//   - Easyship:   BE, HK, SG (opened 26 Dec 2026 after Easyship passed on the UK store),
//     plus the Stripe countries where the seller links their own courier in Easyship
// NinjaVan (ID, MY, PH, SG, TH, VN) is intentionally EXCLUDED: the carrier was
// never tested end-to-end. Singapore, Malaysia and Thailand ship with Easyship
// instead; Stripe does not support sellers in ID, PH or VN.
// Countries with no carrier at all (e.g. BR, JP, SA, AE) are excluded by
// virtue of not being listed. Sign-up and "add a store" both use this list.
export const SUPPORTED_SHIPPING_COUNTRY_CODES: ReadonlySet<string> = new Set([
  "AU", "CA", "DE", "ES", "FR", "GB", "IE", "IT", "NL", "NZ", "US",
  "IN",
  "BE", "HK", "SG",
  "AT", "BG", "HR", "CY", "CZ", "DK", "EE", "FI", "GR", "HU", "LV", "LT", "LU", "MT", "PL", "PT", "RO", "SK", "SI", "SE",
  "NO", "CH", "JP", "MY", "TH", "AE", "MX",
]);

export function isSupportedStoreCountry(code: string): boolean {
  return SUPPORTED_SHIPPING_COUNTRY_CODES.has(code.toUpperCase());
}
