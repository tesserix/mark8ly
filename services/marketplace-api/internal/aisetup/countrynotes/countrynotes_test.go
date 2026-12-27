package countrynotes

import (
	"strings"
	"testing"
)

func TestCountryNotes(t *testing.T) {
	for country, want := range map[string]string{
		"AU": "Australian Consumer Law", "au": "Australian Consumer Law",
		"GB": "14 days", "UK": "14 days", "US": "no federal", "IN": "E-Commerce", "NZ": "Consumer Guarantees Act",
		"CA": "province", "IE": "14 days", "DE": "14 days", "FR": "14 days", "ZZ": "local consumer law",
	} {
		got := strings.Join(For(country), " ")
		if !strings.Contains(got, want) {
			t.Errorf("%s: want %q in %q", country, want, got)
		}
	}
}
