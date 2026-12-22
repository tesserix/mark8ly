package contactinfo

import "testing"

func TestValidPhone(t *testing.T) {
	for in, want := range map[string]bool{
		"": true, "+91 98200 12345": true, "(02) 9876-5432": true,
		"123": false, "call me maybe": false, "+1234567890123456": false,
	} {
		if got := ValidPhone(in); got != want {
			t.Errorf("ValidPhone(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestValidPostalCode(t *testing.T) {
	for _, c := range []struct {
		country, code string
		want          bool
	}{
		{"IN", "560001", true}, {"in", "400020", true},
		{"IN", "12AB", false}, {"IN", "056000", false}, {"IN", "5600011", false},
		{"AU", "2000", true}, {"AU", "200", false}, {"AU", "20000", false},
		{"GB", "SW1A 1AA", true}, // countries without a rule pass through
	} {
		if got := ValidPostalCode(c.country, c.code); got != c.want {
			t.Errorf("ValidPostalCode(%q, %q) = %v, want %v", c.country, c.code, got, c.want)
		}
	}
}
