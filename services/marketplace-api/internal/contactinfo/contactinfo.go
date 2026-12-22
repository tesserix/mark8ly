// Package contactinfo checks phone numbers and postcodes typed by buyers
// and merchants, so a carrier never meets one it will refuse.
package contactinfo

import (
	"regexp"
	"strings"
)

var phoneChars = regexp.MustCompile(`^\+?[0-9 ()\-.]+$`)

// ValidPhone accepts a typed phone number from any country: an optional
// leading +, digits and common separators, 7 to 15 digits (the E.164
// maximum). Empty means "no phone" and is allowed.
func ValidPhone(s string) bool {
	if s == "" {
		return true
	}
	if !phoneChars.MatchString(s) {
		return false
	}
	n := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n++
		}
	}
	return n >= 7 && n <= 15
}

// postalCodeRules covers the countries Mark8ly sells in; other countries
// pass through unchecked.
var postalCodeRules = map[string]*regexp.Regexp{
	"IN": regexp.MustCompile(`^[1-9][0-9]{5}$`),
	"AU": regexp.MustCompile(`^[0-9]{4}$`),
}

// ValidPostalCode reports whether code is a well-formed postcode for the
// ISO country. Unknown countries are accepted.
func ValidPostalCode(country, code string) bool {
	rule, ok := postalCodeRules[strings.ToUpper(strings.TrimSpace(country))]
	return !ok || rule.MatchString(strings.TrimSpace(code))
}
