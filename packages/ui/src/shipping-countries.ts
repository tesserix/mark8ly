// Countries a store may be created in: those a tested shipping carrier can fulfil. Mirrors the
// carriers' own SupportedCountries() in services/marketplace-api/internal/shipping:
//   - ShipEngine: AU, CA, DE, ES, FR, GB, IE, IT, NL, NZ, US
//   - Delhivery:  IN
// NinjaVan (ID, MY, PH, SG, TH, VN) is intentionally EXCLUDED: Southeast Asia
// is no longer offered (8 Dec 2026) and the carrier was never tested end-to-end.
// Countries with no carrier at all (e.g. BR, JP, SA, AE) are excluded by
// virtue of not being listed. Sign-up and "add a store" both use this list.
export const SUPPORTED_SHIPPING_COUNTRY_CODES: ReadonlySet<string> = new Set([
  "AU", "CA", "DE", "ES", "FR", "GB", "IE", "IT", "NL", "NZ", "US",
  "IN",
]);

export function isSupportedStoreCountry(code: string): boolean {
  return SUPPORTED_SHIPPING_COUNTRY_CODES.has(code.toUpperCase());
}
