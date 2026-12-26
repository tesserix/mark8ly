// Countries a store may be created in: those a tested shipping carrier can fulfil. Mirrors the
// carriers' own SupportedCountries() in services/marketplace-api/internal/shipping:
//   - ShipEngine: AU, CA, DE, ES, FR, GB, IE, IT, NL, NZ, US
//   - Delhivery:  IN
// NinjaVan (ID, MY, PH, SG, TH, VN) is intentionally EXCLUDED: the carrier was never tested.
// Easyship-only countries (BE, HK, SG and 27 more) were opened and closed again on 26 Dec 2026:
// Easyship is offered in GB only, where it was tested. Countries with no tested carrier are
// excluded by not being listed. Sign-up and "add a store" both use this list.
export const SUPPORTED_SHIPPING_COUNTRY_CODES: ReadonlySet<string> = new Set([
  "AU", "CA", "DE", "ES", "FR", "GB", "IE", "IT", "NL", "NZ", "US",
  "IN",
]);

export function isSupportedStoreCountry(code: string): boolean {
  return SUPPORTED_SHIPPING_COUNTRY_CODES.has(code.toUpperCase());
}
