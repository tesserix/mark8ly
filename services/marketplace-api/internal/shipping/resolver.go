package shipping

import (
	"fmt"
	"strings"
)

// NewCarrier constructs a Carrier implementation for the named provider.
// Supported providers: "shipengine", "delhivery", "ninjavan".
// mode must be "test" or "live". secretKey is only required by providers
// that use OAuth (NinjaVan); pass "" for others. countryCode is optional
// and only used by NinjaVan to select the country API endpoint.
func NewCarrier(provider, apiKey, secretKey, mode string, countryCode ...string) (Carrier, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("shipping: NewCarrier: apiKey is required")
	}
	if mode != "test" && mode != "live" {
		return nil, fmt.Errorf("shipping: NewCarrier: mode must be \"test\" or \"live\", got %q", mode)
	}

	if IsSimulatedProvider(provider) {
		return newSimulatedCarrier(provider, apiKey, mode)
	}
	switch AdapterProvider(provider) {
	case "easyship":
		return NewEasyship(apiKey, mode, nil)
	case "shippit":
		return NewShippitCarrier(apiKey, mode, nil)
	case "shipengine":
		if (mode == "test") != strings.HasPrefix(apiKey, "TEST_") {
			return nil, fmt.Errorf("shipping: ShipEngine credential does not match the selected mode")
		}
		return newShipStationV2Carrier(apiKey), nil
	case "delhivery":
		carrier := NewDelhiveryCarrier(apiKey, mode)
		carrier.managed = IsManagedProvider(provider)
		if carrier.managed && mode == "test" {
			carrier.baseURL = delhiverySandboxURL
		}
		return carrier, nil
	case "ninjavan":
		if secretKey == "" {
			return nil, fmt.Errorf("shipping: NewCarrier: secretKey is required for ninjavan")
		}
		// P18 audit: previously, an empty countryCode silently defaulted to "sg"
		// inside NewNinjaVanCarrier, which would silently route VN / MY / TH / PH
		// / ID requests to the SG endpoint. Require an explicit country.
		if len(countryCode) == 0 || strings.TrimSpace(countryCode[0]) == "" {
			return nil, fmt.Errorf("shipping: NewCarrier: countryCode is required for ninjavan")
		}
		return NewNinjaVanCarrier(apiKey, secretKey, mode, countryCode[0]), nil
	default:
		return nil, fmt.Errorf("shipping: NewCarrier: unknown provider %q", provider)
	}
}

// ResolveForCountry filters the supplied carriers to those that support the
// given ISO 3166-1 alpha-2 country code. Returns an empty slice (never nil)
// when no carrier matches.
func ResolveForCountry(countryCode string, carriers []Carrier) []Carrier {
	cc := strings.ToUpper(countryCode)
	matched := make([]Carrier, 0, len(carriers))
	for _, c := range carriers {
		for _, supported := range c.SupportedCountries() {
			if supported == cc {
				matched = append(matched, c)
				break
			}
		}
	}
	return matched
}
