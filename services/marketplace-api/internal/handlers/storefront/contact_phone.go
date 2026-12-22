package storefront

import "regexp"

var contactPhoneChars = regexp.MustCompile(`^\+?[0-9 ()\-.]+$`)

// validContactPhone accepts a typed phone number from any country: an
// optional leading +, digits and common separators, 7 to 15 digits (the
// E.164 maximum). Empty means "no phone" and is allowed.
func validContactPhone(s string) bool {
	if s == "" {
		return true
	}
	if !contactPhoneChars.MatchString(s) {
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
